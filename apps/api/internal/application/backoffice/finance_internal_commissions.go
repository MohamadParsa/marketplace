package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceInternalCommissionRateInput struct {
	StoreID        string     `json:"store_id"`
	CategoryID     string     `json:"category_id"`
	Role           string     `json:"role"`
	RateBPS        int64      `json:"rate_bps"`
	ValidFrom      time.Time  `json:"valid_from"`
	ValidTo        *time.Time `json:"valid_to,omitempty"`
	IdempotencyKey string     `json:"idempotency_key"`
}

type FinanceInternalCommissionAssignmentInput struct {
	PersonID       string     `json:"person_id"`
	StoreID        string     `json:"store_id"`
	CategoryID     string     `json:"category_id"`
	Role           string     `json:"role"`
	ValidFrom      time.Time  `json:"valid_from"`
	ValidTo        *time.Time `json:"valid_to,omitempty"`
	IdempotencyKey string     `json:"idempotency_key"`
}

type FinanceInternalCommissionCalculationInput struct {
	SchemaVersion           int       `json:"schema_version"`
	EventID                 string    `json:"event_id"`
	Source                  string    `json:"source"`
	SourceVersion           int       `json:"source_version"`
	CommissionCalculationID string    `json:"commission_calculation_id,omitempty"`
	OrderID                 string    `json:"order_id,omitempty"`
	PurchaseID              string    `json:"purchase_id,omitempty"`
	ItemID                  string    `json:"item_id,omitempty"`
	StoreID                 string    `json:"store_id,omitempty"`
	CategoryID              string    `json:"category_id,omitempty"`
	Role                    string    `json:"role,omitempty"`
	AssignmentID            string    `json:"assignment_id,omitempty"`
	Currency                string    `json:"currency,omitempty"`
	SaleUnitAmount          int64     `json:"sale_unit_amount,omitempty"`
	Quantity                int       `json:"quantity,omitempty"`
	BaseAmount              int64     `json:"base_amount,omitempty"`
	OccurredAt              time.Time `json:"occurred_at"`
	Replay                  bool      `json:"replay,omitempty"`
}

type FinanceInternalCommissionCalculationResult struct {
	Calculation finance.InternalCommissionCalculation `json:"calculation"`
	Replayed    bool                                  `json:"replayed"`
}

type FinanceInternalCommissionAdjustmentInput struct {
	CalculationID  string `json:"calculation_id"`
	OrderID        string `json:"order_id"`
	ItemID         string `json:"item_id"`
	PersonID       string `json:"person_id,omitempty"`
	Role           string `json:"role"`
	Kind           string `json:"kind"`
	Amount         int64  `json:"amount"`
	Quantity       int    `json:"quantity"`
	Currency       string `json:"currency"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key"`
}

type FinanceInternalCommissionsView struct {
	Rates        []finance.InternalCommissionRate        `json:"rates"`
	Assignments  []finance.InternalCommissionAssignment  `json:"assignments"`
	Calculations []finance.InternalCommissionCalculation `json:"calculations"`
	Adjustments  []finance.InternalCommissionAdjustment  `json:"adjustments"`
}

func (s *Service) CreateInternalCommissionRate(ctx context.Context, actor identity.User, input FinanceInternalCommissionRateInput) (finance.InternalCommissionRate, error) {
	input.StoreID, input.CategoryID, input.Role = strings.TrimSpace(input.StoreID), strings.TrimSpace(input.CategoryID), strings.TrimSpace(input.Role)
	if !validInternalCommissionDimensions(input.StoreID, input.CategoryID, input.Role) || input.RateBPS < 0 || input.RateBPS > 10000 || input.ValidFrom.IsZero() || input.ValidTo != nil && !input.ValidFrom.Before(*input.ValidTo) || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 {
		return finance.InternalCommissionRate{}, ErrInvalid
	}
	fingerprint, err := internalCommissionFingerprint(input)
	if err != nil {
		return finance.InternalCommissionRate{}, ErrInvalid
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.InternalCommissionRate{}, err
	}
	rate := finance.InternalCommissionRate{ID: id, StoreID: input.StoreID, CategoryID: input.CategoryID, Role: input.Role, RateBPS: input.RateBPS, ValidFrom: input.ValidFrom, ValidTo: input.ValidTo, Active: true, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, Version: 1, CreatedAt: s.clock.Now(), CreatedBy: actor.ID}
	err = s.repository.Update(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceInternalCommissionRates {
			if existing.IdempotencyKey == input.IdempotencyKey {
				if existing.Fingerprint != fingerprint {
					return ErrConflict
				}
				rate = existing
				return nil
			}
			if existing.Active && existing.StoreID == input.StoreID && existing.CategoryID == input.CategoryID && existing.Role == input.Role && internalCommissionRangesOverlap(existing.ValidFrom, existing.ValidTo, input.ValidFrom, input.ValidTo) {
				return ErrConflict
			}
			if existing.StoreID == input.StoreID && existing.CategoryID == input.CategoryID && existing.Role == input.Role && existing.Version >= rate.Version {
				rate.Version = existing.Version + 1
			}
		}
		state.FinanceInternalCommissionRates = append(state.FinanceInternalCommissionRates, rate)
		return nil
	})
	return rate, err
}

func (s *Service) CreateInternalCommissionAssignment(ctx context.Context, actor identity.User, input FinanceInternalCommissionAssignmentInput) (finance.InternalCommissionAssignment, error) {
	input.PersonID, input.StoreID, input.CategoryID, input.Role = strings.TrimSpace(input.PersonID), strings.TrimSpace(input.StoreID), strings.TrimSpace(input.CategoryID), strings.TrimSpace(input.Role)
	if input.PersonID == "" || !textBound(input.PersonID, 160) || !validInternalCommissionDimensions(input.StoreID, input.CategoryID, input.Role) || input.ValidFrom.IsZero() || input.ValidTo != nil && !input.ValidFrom.Before(*input.ValidTo) || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 {
		return finance.InternalCommissionAssignment{}, ErrInvalid
	}
	fingerprint, err := internalCommissionFingerprint(input)
	if err != nil {
		return finance.InternalCommissionAssignment{}, ErrInvalid
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.InternalCommissionAssignment{}, err
	}
	assignment := finance.InternalCommissionAssignment{ID: id, PersonID: input.PersonID, StoreID: input.StoreID, CategoryID: input.CategoryID, Role: input.Role, ValidFrom: input.ValidFrom, ValidTo: input.ValidTo, Active: true, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, Version: 1, CreatedAt: s.clock.Now(), CreatedBy: actor.ID}
	err = s.repository.Update(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceInternalCommissionAssignments {
			if existing.IdempotencyKey == input.IdempotencyKey {
				if existing.Fingerprint != fingerprint {
					return ErrConflict
				}
				assignment = existing
				return nil
			}
			if existing.PersonID == input.PersonID && existing.StoreID == input.StoreID && existing.CategoryID == input.CategoryID && existing.Role == input.Role && existing.Active && internalCommissionRangesOverlap(existing.ValidFrom, existing.ValidTo, input.ValidFrom, input.ValidTo) {
				return ErrConflict
			}
			if existing.PersonID == input.PersonID && existing.StoreID == input.StoreID && existing.CategoryID == input.CategoryID && existing.Role == input.Role && existing.Version >= assignment.Version {
				assignment.Version = existing.Version + 1
			}
		}
		state.FinanceInternalCommissionAssignments = append(state.FinanceInternalCommissionAssignments, assignment)
		return nil
	})
	return assignment, err
}

func (s *Service) ReadInternalCommissionRates(ctx context.Context, actor identity.User) ([]finance.InternalCommissionRate, error) {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return nil, ErrForbidden
	}
	return slices.Clone(state.FinanceInternalCommissionRates), nil
}

func (s *Service) ReadFinanceInternalCommissions(ctx context.Context, actor identity.User) (FinanceInternalCommissionsView, error) {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return FinanceInternalCommissionsView{}, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return FinanceInternalCommissionsView{}, ErrForbidden
	}
	return FinanceInternalCommissionsView{
		Rates: slices.Clone(state.FinanceInternalCommissionRates), Assignments: slices.Clone(state.FinanceInternalCommissionAssignments), Calculations: slices.Clone(state.FinanceInternalCommissionCalculations), Adjustments: slices.Clone(state.FinanceInternalCommissionAdjustments),
	}, nil
}

func (s *Service) CalculateInternalCommission(ctx context.Context, actor identity.User, input FinanceInternalCommissionCalculationInput) (FinanceInternalCommissionCalculationResult, error) {
	if err := authorizeFinanceRecord(s, ctx, actor); err != nil {
		return FinanceInternalCommissionCalculationResult{}, err
	}
	normalizeInternalCommissionCalculationInput(&input)
	if input.SchemaVersion != 1 || input.Source != "cherriva" || input.SourceVersion < 1 || input.EventID == "" || !textBound(input.EventID, 128) || input.SaleUnitAmount < 0 || input.Quantity < 0 || input.BaseAmount < 0 {
		return FinanceInternalCommissionCalculationResult{}, ErrInvalid
	}
	fingerprint, err := internalCommissionFingerprint(struct {
		Input FinanceInternalCommissionCalculationInput `json:"input"`
	}{Input: func() FinanceInternalCommissionCalculationInput { copy := input; copy.Replay = false; return copy }()})
	if err != nil {
		return FinanceInternalCommissionCalculationResult{}, ErrInvalid
	}
	result := FinanceInternalCommissionCalculationResult{}
	err = s.repository.Update(ctx, func(state *Workspace) error {
		index := slices.IndexFunc(state.FinanceInternalCommissionCalculations, func(item finance.InternalCommissionCalculation) bool { return item.EventID == input.EventID })
		if index >= 0 {
			current := &state.FinanceInternalCommissionCalculations[index]
			if current.PayloadHash != fingerprint {
				return ErrConflict
			}
			if input.Replay && current.Status == finance.InternalCommissionException {
				replayInput := input
				if replayInput.OccurredAt.IsZero() {
					replayInput.OccurredAt = current.OccurredAt
				}
				state.FinanceInternalCommissionCalculations[index] = buildInternalCommissionCalculation(*state, replayInput, actor.ID, current.ID, fingerprint, s.clock.Now())
				current = &state.FinanceInternalCommissionCalculations[index]
			}
			result.Calculation, result.Replayed = *current, true
			return nil
		}
		now := s.clock.Now()
		calculation := buildInternalCommissionCalculation(*state, input, actor.ID, "internal-commission:"+input.EventID, fingerprint, now)
		state.FinanceInternalCommissionCalculations = append(state.FinanceInternalCommissionCalculations, calculation)
		result.Calculation = calculation
		return nil
	})
	return result, err
}

func (s *Service) RecordInternalCommissionAdjustment(ctx context.Context, actor identity.User, input FinanceInternalCommissionAdjustmentInput) (finance.InternalCommissionAdjustment, error) {
	input.CalculationID, input.OrderID, input.ItemID, input.PersonID, input.Role, input.Kind, input.Currency, input.Reason, input.IdempotencyKey = strings.TrimSpace(input.CalculationID), strings.TrimSpace(input.OrderID), strings.TrimSpace(input.ItemID), strings.TrimSpace(input.PersonID), strings.TrimSpace(input.Role), strings.TrimSpace(input.Kind), strings.TrimSpace(input.Currency), strings.TrimSpace(input.Reason), strings.TrimSpace(input.IdempotencyKey)
	if input.CalculationID == "" || input.OrderID == "" || input.ItemID == "" || input.Role == "" || (input.Kind != finance.InternalCommissionAdjustmentCancellation && input.Kind != finance.InternalCommissionAdjustmentReturn) || input.Quantity <= 0 || input.Currency == "" || input.Reason == "" || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || !textBound(input.Reason, 1000) {
		return finance.InternalCommissionAdjustment{}, ErrInvalid
	}
	var result finance.InternalCommissionAdjustment
	err := s.repository.Update(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceInternalCommissionAdjustments {
			if existing.IdempotencyKey != input.IdempotencyKey {
				continue
			}
			if existing.CalculationID != input.CalculationID || existing.OrderID != input.OrderID || existing.ItemID != input.ItemID || existing.PersonID != input.PersonID || existing.Role != input.Role || existing.Kind != input.Kind || existing.Amount != input.Amount || existing.Quantity != input.Quantity || existing.Currency != input.Currency || existing.Reason != input.Reason {
				return ErrConflict
			}
			result = existing
			return nil
		}
		calculationIndex := slices.IndexFunc(state.FinanceInternalCommissionCalculations, func(item finance.InternalCommissionCalculation) bool {
			return item.ID == input.CalculationID && item.OrderID == input.OrderID && item.ItemID == input.ItemID && item.Role == input.Role
		})
		if calculationIndex < 0 {
			return ErrNotFound
		}
		calculation := state.FinanceInternalCommissionCalculations[calculationIndex]
		if input.PersonID != "" && calculation.PersonID != input.PersonID {
			return ErrConflict
		}
		id, e := s.identifiers.Token()
		if e != nil {
			return e
		}
		result = finance.InternalCommissionAdjustment{ID: id, CalculationID: input.CalculationID, OrderID: input.OrderID, ItemID: input.ItemID, PersonID: calculation.PersonID, Role: input.Role, Kind: input.Kind, Amount: input.Amount, Quantity: input.Quantity, Currency: input.Currency, Reason: input.Reason, IdempotencyKey: input.IdempotencyKey, CreatedAt: s.clock.Now(), CreatedBy: actor.ID}
		state.FinanceInternalCommissionAdjustments = append(state.FinanceInternalCommissionAdjustments, result)
		return nil
	})
	return result, err
}

func buildInternalCommissionCalculation(state Workspace, input FinanceInternalCommissionCalculationInput, createdBy, id, fingerprint string, now time.Time) finance.InternalCommissionCalculation {
	calculation := finance.InternalCommissionCalculation{ID: id, EventID: input.EventID, Source: input.Source, SourceVersion: input.SourceVersion, CommissionCalculationID: input.CommissionCalculationID, OrderID: input.OrderID, PurchaseID: input.PurchaseID, ItemID: input.ItemID, StoreID: input.StoreID, CategoryID: input.CategoryID, Role: input.Role, Currency: input.Currency, SaleUnitAmount: input.SaleUnitAmount, Quantity: input.Quantity, BaseAmount: input.BaseAmount, Status: finance.InternalCommissionException, DebtStatus: finance.InternalCommissionDebtPending, PayloadHash: fingerprint, OccurredAt: input.OccurredAt, CalculatedAt: now, CreatedBy: createdBy}
	if calculation.OccurredAt.IsZero() {
		calculation.OccurredAt = now
	}
	setException := func(code string) finance.InternalCommissionCalculation {
		calculation.Status, calculation.ExceptionCode, calculation.CommissionAmount = finance.InternalCommissionException, code, 0
		return calculation
	}
	if calculation.Role == "" {
		return setException("role_required_policy_pending")
	}
	if !validInternalCommissionRole(calculation.Role) {
		return setException("invalid_role")
	}
	source, sourceCode := findInternalCommissionSource(state, input)
	if sourceCode != "" {
		return setException(sourceCode)
	}
	if source != nil {
		if calculation.OrderID != "" && calculation.OrderID != source.OrderID {
			return setException("order_id_mismatch")
		}
		if calculation.PurchaseID != "" && calculation.PurchaseID != source.PurchaseID {
			return setException("purchase_id_mismatch")
		}
		if calculation.ItemID != "" && calculation.ItemID != source.ItemID {
			return setException("item_id_mismatch")
		}
		if calculation.StoreID != "" && calculation.StoreID != source.StoreID {
			return setException("store_id_mismatch")
		}
		if calculation.CategoryID != "" && calculation.CategoryID != source.CategoryID {
			return setException("category_id_mismatch")
		}
		if calculation.Currency != "" && calculation.Currency != source.Currency {
			return setException("currency_mismatch")
		}
		if input.OccurredAt.IsZero() && !source.OccurredAt.IsZero() {
			calculation.OccurredAt = source.OccurredAt
		}
		calculation.CommissionCalculationID = source.ID
		if calculation.OrderID == "" {
			calculation.OrderID = source.OrderID
		}
		if calculation.PurchaseID == "" {
			calculation.PurchaseID = source.PurchaseID
		}
		if calculation.ItemID == "" {
			calculation.ItemID = source.ItemID
		}
		if calculation.StoreID == "" {
			calculation.StoreID = source.StoreID
		}
		if calculation.CategoryID == "" {
			calculation.CategoryID = source.CategoryID
		}
		if calculation.Currency == "" {
			calculation.Currency = source.Currency
		}
		if calculation.SaleUnitAmount == 0 {
			calculation.SaleUnitAmount = source.SaleUnitAmount
		} else if calculation.SaleUnitAmount != source.SaleUnitAmount {
			return setException("sale_unit_amount_mismatch")
		}
		if calculation.Quantity == 0 {
			calculation.Quantity = source.Quantity
		} else if calculation.Quantity != source.Quantity {
			return setException("quantity_mismatch")
		}
		if calculation.BaseAmount == 0 {
			calculation.BaseAmount = source.BaseAmount
		} else if calculation.BaseAmount != source.BaseAmount {
			return setException("base_amount_mismatch")
		}
		if source.Status != finance.CommissionAccepted {
			return setException("source_commission_exception")
		}
	}
	if calculation.OrderID == "" || calculation.ItemID == "" || calculation.StoreID == "" || calculation.CategoryID == "" || calculation.Currency == "" {
		return setException("missing_source_snapshot")
	}
	if calculation.Quantity <= 0 || calculation.BaseAmount <= 0 {
		return setException("invalid_base_snapshot")
	}
	if calculation.SaleUnitAmount == 0 {
		if calculation.BaseAmount%int64(calculation.Quantity) != 0 {
			return setException("invalid_base_snapshot")
		}
		calculation.SaleUnitAmount = calculation.BaseAmount / int64(calculation.Quantity)
	}
	if calculation.SaleUnitAmount <= 0 || calculation.SaleUnitAmount*int64(calculation.Quantity) != calculation.BaseAmount {
		return setException("base_amount_mismatch")
	}
	roleCount := 0
	seenRoles := map[string]bool{}
	for _, assignment := range state.FinanceInternalCommissionAssignments {
		if assignment.Active && assignment.StoreID == calculation.StoreID && assignment.CategoryID == calculation.CategoryID && !atOutsideInternalCommissionRange(calculation.OccurredAt, assignment.ValidFrom, assignment.ValidTo) {
			if !seenRoles[assignment.Role] {
				seenRoles[assignment.Role] = true
				roleCount++
			}
		}
	}
	if roleCount > 1 {
		return setException("role_combination_policy_pending")
	}
	assignments := matchingInternalCommissionAssignments(state.FinanceInternalCommissionAssignments, calculation.StoreID, calculation.CategoryID, calculation.Role, calculation.OccurredAt)
	if input.AssignmentID != "" {
		assignments = slices.DeleteFunc(assignments, func(assignment finance.InternalCommissionAssignment) bool { return assignment.ID != input.AssignmentID })
		if len(assignments) == 0 {
			return setException("assignment_not_found")
		}
	}
	if len(assignments) == 0 {
		return setException("missing_assignment")
	}
	if len(assignments) > 1 {
		return setException("multiple_assignments_policy_pending")
	}
	assignment := assignments[0]
	calculation.PersonID, calculation.AssignmentID, calculation.AssignmentVersion = assignment.PersonID, assignment.ID, assignment.Version
	rate := applicableInternalCommissionRate(state.FinanceInternalCommissionRates, calculation.StoreID, calculation.CategoryID, calculation.Role, calculation.OccurredAt)
	if rate == nil {
		return setException("missing_internal_commission_rate")
	}
	calculation.RateID, calculation.RateVersion, calculation.RateBPS = rate.ID, rate.Version, rate.RateBPS
	calculation.CommissionAmount = calculateCommissionAmount(calculation.BaseAmount, rate.RateBPS)
	calculation.Status, calculation.ExceptionCode = finance.InternalCommissionCalculated, ""
	return calculation
}

func atOutsideInternalCommissionRange(at, from time.Time, to *time.Time) bool {
	return at.Before(from) || to != nil && !at.Before(*to)
}

func findInternalCommissionSource(state Workspace, input FinanceInternalCommissionCalculationInput) (*finance.CommissionCalculation, string) {
	if input.CommissionCalculationID != "" {
		index := slices.IndexFunc(state.FinanceCommissionCalculations, func(item finance.CommissionCalculation) bool { return item.ID == input.CommissionCalculationID })
		if index < 0 {
			return nil, "commission_calculation_not_found"
		}
		return &state.FinanceCommissionCalculations[index], ""
	}
	candidates := []*finance.CommissionCalculation{}
	for i := range state.FinanceCommissionCalculations {
		item := &state.FinanceCommissionCalculations[i]
		if item.Status == finance.CommissionAccepted && input.OrderID != "" && input.ItemID != "" && item.OrderID == input.OrderID && item.ItemID == input.ItemID {
			candidates = append(candidates, item)
		}
	}
	if len(candidates) == 0 {
		if input.BaseAmount > 0 {
			return nil, ""
		}
		return nil, "commission_calculation_not_found"
	}
	if len(candidates) > 1 {
		return nil, "multiple_commission_calculations"
	}
	return candidates[0], ""
}

func matchingInternalCommissionAssignments(assignments []finance.InternalCommissionAssignment, storeID, categoryID, role string, at time.Time) []finance.InternalCommissionAssignment {
	result := []finance.InternalCommissionAssignment{}
	for _, assignment := range assignments {
		if assignment.Active && assignment.StoreID == storeID && assignment.CategoryID == categoryID && assignment.Role == role && !at.Before(assignment.ValidFrom) && (assignment.ValidTo == nil || at.Before(*assignment.ValidTo)) {
			result = append(result, assignment)
		}
	}
	return result
}

func applicableInternalCommissionRate(rates []finance.InternalCommissionRate, storeID, categoryID, role string, at time.Time) *finance.InternalCommissionRate {
	var selected *finance.InternalCommissionRate
	for i := range rates {
		rate := &rates[i]
		if !rate.Active || rate.StoreID != storeID || rate.CategoryID != categoryID || rate.Role != role || at.Before(rate.ValidFrom) || rate.ValidTo != nil && !at.Before(*rate.ValidTo) {
			continue
		}
		if selected == nil || rate.Version > selected.Version {
			selected = rate
		}
	}
	return selected
}

func validInternalCommissionDimensions(storeID, categoryID, role string) bool {
	return storeID != "" && categoryID != "" && textBound(storeID, 160) && textBound(categoryID, 160) && validInternalCommissionRole(role)
}

func validInternalCommissionRole(role string) bool {
	return role == finance.InternalCommissionRoleOperator || role == finance.InternalCommissionRoleRepresentative || role == finance.InternalCommissionRoleSupervisor
}

func internalCommissionRangesOverlap(fromA time.Time, toA *time.Time, fromB time.Time, toB *time.Time) bool {
	if toA != nil && !fromB.Before(*toA) || toB != nil && !fromA.Before(*toB) {
		return false
	}
	return true
}

func internalCommissionFingerprint(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(payload)
	return hex.EncodeToString(hash[:]), nil
}

func normalizeInternalCommissionCalculationInput(input *FinanceInternalCommissionCalculationInput) {
	input.EventID, input.Source, input.CommissionCalculationID = strings.TrimSpace(input.EventID), strings.TrimSpace(input.Source), strings.TrimSpace(input.CommissionCalculationID)
	input.OrderID, input.PurchaseID, input.ItemID = strings.TrimSpace(input.OrderID), strings.TrimSpace(input.PurchaseID), strings.TrimSpace(input.ItemID)
	input.StoreID, input.CategoryID, input.Role, input.AssignmentID, input.Currency = strings.TrimSpace(input.StoreID), strings.TrimSpace(input.CategoryID), strings.TrimSpace(input.Role), strings.TrimSpace(input.AssignmentID), strings.TrimSpace(input.Currency)
}
