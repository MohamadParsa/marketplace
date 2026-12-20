package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

type FinanceSettlementLineInput struct {
	SourceType   string `json:"source_type"`
	SourceID     string `json:"source_id"`
	SourceAmount int64  `json:"source_amount"`
	Amount       int64  `json:"amount"`
}

type FinanceSettlementInput struct {
	Manual             *FinanceManualPayout         `json:"-"`
	EnforceEligibility bool                         `json:"-"`
	Kind               string                       `json:"kind"`
	PartyID            string                       `json:"party_id"`
	Currency           string                       `json:"currency"`
	Lines              []FinanceSettlementLineInput `json:"lines"`
	IdempotencyKey     string                       `json:"idempotency_key"`
}

type FinanceSettlementApprovalInput struct {
	ID             string `json:"id"`
	Version        int    `json:"version"`
	IdempotencyKey string `json:"idempotency_key"`
}

type FinanceSettlementPaymentInput struct {
	EffectiveAt       *time.Time                  `json:"effective_at,omitempty"`
	Allocations       []finance.PaymentAllocation `json:"allocations,omitempty"`
	SettlementID      string                      `json:"settlement_id"`
	Version           int                         `json:"version"`
	Mode              string                      `json:"mode"`
	ExternalAmount    int64                       `json:"external_amount"`
	OffsetAmount      int64                       `json:"offset_amount"`
	ExternalReference string                      `json:"external_reference,omitempty"`
	PolicyReference   string                      `json:"policy_reference,omitempty"`
	OffsetApproved    bool                        `json:"offset_approved"`
	IdempotencyKey    string                      `json:"idempotency_key"`
}

type FinanceSettlementsView struct {
	SourceLabels map[string]FinanceSettlementSourceLabel `json:"source_labels,omitempty"`
	PartyNames   map[string]string                       `json:"party_names,omitempty"`
	Documents    []finance.SettlementDocument            `json:"documents"`
	Payments     []finance.SettlementPayment             `json:"payments"`
}

func (s *Service) CreateFinanceSettlement(ctx context.Context, actor identity.User, input FinanceSettlementInput) (finance.SettlementDocument, error) {
	input.Kind, input.PartyID, input.Currency, input.IdempotencyKey = strings.TrimSpace(input.Kind), strings.TrimSpace(input.PartyID), strings.TrimSpace(input.Currency), strings.TrimSpace(input.IdempotencyKey)
	if !validSettlementKind(input.Kind) || input.PartyID == "" || !textBound(input.PartyID, 160) || input.Currency == "" || !textBound(input.Currency, 12) || len(input.Lines) == 0 || len(input.Lines) > 100 || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 {
		return finance.SettlementDocument{}, ErrInvalid
	}
	var receiptHash string
	if input.Manual != nil {
		manual := *input.Manual
		input.Manual = &manual
		input.EnforceEligibility = true
		if input.Kind != finance.SettlementKindSellerPayout || input.Currency != "IRR" {
			return finance.SettlementDocument{}, ErrInvalid
		}
		if err := input.Manual.normalize(s.clock.Now()); err != nil {
			return finance.SettlementDocument{}, err
		}
		if len(input.Manual.Receipt) > 0 {
			sum := sha256.Sum256(input.Manual.Receipt)
			receiptHash = hex.EncodeToString(sum[:])
		}
	}
	var payloadValue any = input
	if input.Manual != nil {
		payloadValue = struct {
			Settlement  FinanceSettlementInput
			Payment     *FinanceManualPayout
			ReceiptHash string
		}{input, input.Manual, receiptHash}
	}
	payload, err := json.Marshal(payloadValue)
	if err != nil {
		return finance.SettlementDocument{}, ErrInvalid
	}
	hash := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(hash[:])
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.SettlementDocument{}, err
	}
	document := finance.SettlementDocument{ManagedEligibility: input.EnforceEligibility && sellerBalanceSettlement(input.Kind), ID: id, Kind: input.Kind, PartyID: input.PartyID, Currency: input.Currency, Status: finance.SettlementDraft, Lines: []finance.SettlementLine{}, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, CreatedAt: s.clock.Now(), CreatedBy: actor.ID, Version: 1}
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) || input.Manual != nil && !allowsAction(current, FinanceApprove) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceSettlementDocuments {
			if existing.IdempotencyKey != input.IdempotencyKey {
				continue
			}
			if existing.Fingerprint != fingerprint {
				return ErrConflict
			}
			document = existing
			return nil
		}
		var total int64
		seenSources := map[string]bool{}
		eligibility := map[string]FinanceOrderBalance{}
		if input.EnforceEligibility && sellerBalanceSettlement(input.Kind) {
			index := newFinanceOrderIndex(*state, document.CreatedAt.Add(time.Nanosecond))
			for _, order := range state.Orders {
				if order.StoreID == input.PartyID && order.Status != "superseded" {
					for _, item := range order.Items {
						eligibility[item.ID] = buildFinanceOrderBalance(*state, index, order, item, document.CreatedAt)
					}
				}
			}
		}
		for _, lineInput := range input.Lines {
			lineInput.SourceType, lineInput.SourceID = strings.TrimSpace(lineInput.SourceType), strings.TrimSpace(lineInput.SourceID)
			if lineInput.SourceAmount <= 0 || lineInput.Amount <= 0 || lineInput.Amount > lineInput.SourceAmount || lineInput.SourceID == "" || !validSettlementSourceType(lineInput.SourceType) {
				return ErrInvalid
			}
			sourceKey := lineInput.SourceType + ":" + lineInput.SourceID
			if seenSources[sourceKey] {
				return ErrInvalid
			}
			seenSources[sourceKey] = true
			if err := validateSettlementSource(state, input.Kind, input.PartyID, lineInput, input.Currency); err != nil {
				return err
			}
			if input.EnforceEligibility && sellerBalanceSettlement(input.Kind) {
				row, ok := eligibility[lineInput.SourceID]
				if !ok || input.Kind == finance.SettlementKindSellerPayout && (row.Entitlement != lineInput.SourceAmount || row.Available < lineInput.Amount || input.Manual != nil && row.ConfirmedAt != nil && financePayoutDay(input.Manual.EffectiveAt) < financePayoutDay(*row.ConfirmedAt)) ||
					input.Kind == finance.SettlementKindSellerRecovery && (row.RecoveryAvailable < lineInput.Amount || lineInput.SourceAmount != row.RecoveryAvailable+allocatedSettlementSource(state, lineInput.SourceType, lineInput.SourceID)) {
					return ErrConflict
				}
			}
			if allocatedSettlementSource(state, lineInput.SourceType, lineInput.SourceID) > lineInput.SourceAmount-lineInput.Amount {
				return ErrConflict
			}
			if lineInput.Amount > math.MaxInt64-total {
				return ErrInvalid
			}
			total += lineInput.Amount
			lineID, e := s.identifiers.Token()
			if e != nil {
				return e
			}
			document.Lines = append(document.Lines, finance.SettlementLine{ID: lineID, SourceType: lineInput.SourceType, SourceID: lineInput.SourceID, SourceAmount: lineInput.SourceAmount, Amount: lineInput.Amount, Currency: input.Currency})
		}
		document.TotalAmount, document.AllocatedAmount, document.RemainingAmount = total, total, total
		if input.Manual != nil {
			if err := s.completeManualPayout(state, &document, *input.Manual, receiptHash, fingerprint); err != nil {
				return err
			}
		}
		state.FinanceSettlementDocuments = append(state.FinanceSettlementDocuments, document)
		return nil
	})
	return document, err
}

func (s *Service) ReadFinanceSettlements(ctx context.Context, actor identity.User) (FinanceSettlementsView, error) {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return FinanceSettlementsView{}, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return FinanceSettlementsView{}, ErrForbidden
	}
	sources, parties := financeSettlementLabels(state)
	view := FinanceSettlementsView{Documents: slices.Clone(state.FinanceSettlementDocuments), Payments: slices.Clone(state.FinanceSettlementPayments), SourceLabels: map[string]FinanceSettlementSourceLabel{}, PartyNames: map[string]string{}}
	for _, document := range view.Documents {
		party := "store:" + document.PartyID
		if document.Kind == finance.SettlementKindInternalCommission {
			party = "person:" + document.PartyID
		}
		if parties[party] != "" {
			view.PartyNames[party] = parties[party]
		}
		for _, line := range document.Lines {
			key := line.SourceType + ":" + line.SourceID
			if source, ok := sources[key]; ok {
				view.SourceLabels[key] = source
			}
		}
	}
	return view, nil
}

func (s *Service) ApproveFinanceSettlement(ctx context.Context, actor identity.User, input FinanceSettlementApprovalInput) (finance.SettlementDocument, error) {
	input.ID, input.IdempotencyKey = strings.TrimSpace(input.ID), strings.TrimSpace(input.IdempotencyKey)
	if input.ID == "" || input.Version <= 0 || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 {
		return finance.SettlementDocument{}, ErrInvalid
	}
	var result finance.SettlementDocument
	err := s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceApprove) {
			return ErrForbidden
		}
		index := slices.IndexFunc(state.FinanceSettlementDocuments, func(document finance.SettlementDocument) bool { return document.ID == input.ID })
		if index < 0 {
			return ErrNotFound
		}
		document := &state.FinanceSettlementDocuments[index]
		if document.Status == finance.SettlementApproved || document.Status == finance.SettlementPartial || document.Status == finance.SettlementSettled {
			result = *document
			return nil
		}
		if document.Status != finance.SettlementDraft || document.Version != input.Version {
			return ErrConflict
		}
		now := s.clock.Now()
		if document.ManagedEligibility {
			if err := recheckManagedSettlement(*state, *document, nil, now); err != nil {
				return err
			}
		}
		document.Status, document.ApprovedAt, document.ApprovedBy, document.Version = finance.SettlementApproved, &now, actor.ID, document.Version+1
		result = *document
		return nil
	})
	return result, err
}

func (s *Service) RecordFinanceSettlementPayment(ctx context.Context, actor identity.User, input FinanceSettlementPaymentInput) (finance.SettlementPayment, finance.SettlementDocument, error) {
	input.SettlementID, input.Mode, input.ExternalReference, input.PolicyReference, input.IdempotencyKey = strings.TrimSpace(input.SettlementID), strings.TrimSpace(input.Mode), strings.TrimSpace(input.ExternalReference), strings.TrimSpace(input.PolicyReference), strings.TrimSpace(input.IdempotencyKey)
	if input.SettlementID == "" || input.Version <= 0 || !validSettlementPaymentMode(input.Mode) || input.ExternalAmount < 0 || input.OffsetAmount < 0 || input.ExternalAmount > math.MaxInt64-input.OffsetAmount || input.ExternalAmount+input.OffsetAmount <= 0 || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || input.OffsetAmount > 0 && (!input.OffsetApproved || input.PolicyReference == "") || input.ExternalAmount > 0 && input.ExternalReference == "" {
		return finance.SettlementPayment{}, finance.SettlementDocument{}, ErrInvalid
	}
	if input.Mode == finance.SettlementPaymentExternal && input.OffsetAmount != 0 || input.Mode == finance.SettlementPaymentOffset && input.ExternalAmount != 0 {
		return finance.SettlementPayment{}, finance.SettlementDocument{}, ErrInvalid
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return finance.SettlementPayment{}, finance.SettlementDocument{}, ErrInvalid
	}
	hash := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(hash[:])
	var payment finance.SettlementPayment
	var document finance.SettlementDocument
	err = s.updateWithoutBannerMedia(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceSettlementPayments {
			if existing.IdempotencyKey != input.IdempotencyKey {
				continue
			}
			if existing.Fingerprint != fingerprint {
				return ErrConflict
			}
			index := slices.IndexFunc(state.FinanceSettlementDocuments, func(item finance.SettlementDocument) bool { return item.ID == existing.SettlementID })
			if index >= 0 {
				document = state.FinanceSettlementDocuments[index]
			}
			payment = existing
			return nil
		}
		if input.ExternalReference != "" && slices.ContainsFunc(state.FinanceSettlementPayments, func(existing finance.SettlementPayment) bool {
			return existing.ExternalReference == input.ExternalReference
		}) {
			return ErrConflict
		}
		index := slices.IndexFunc(state.FinanceSettlementDocuments, func(item finance.SettlementDocument) bool { return item.ID == input.SettlementID })
		if index < 0 {
			return ErrNotFound
		}
		currentDocument := &state.FinanceSettlementDocuments[index]
		if currentDocument.Status != finance.SettlementApproved && currentDocument.Status != finance.SettlementPartial || currentDocument.Version != input.Version {
			return ErrConflict
		}
		amount := input.ExternalAmount + input.OffsetAmount
		if amount > currentDocument.RemainingAmount {
			return ErrConflict
		}
		id, e := s.identifiers.Token()
		if e != nil {
			return e
		}
		now := s.clock.Now()
		effectiveAt := now
		if input.EffectiveAt != nil {
			if input.EffectiveAt.IsZero() || input.EffectiveAt.After(now) {
				return ErrInvalid
			}
			effectiveAt = *input.EffectiveAt
		}
		allocations, err := settlementPaymentAllocations(*currentDocument, state.FinanceSettlementPayments, input)
		if err != nil {
			return err
		}
		if currentDocument.ManagedEligibility {
			if err := recheckManagedSettlement(*state, *currentDocument, allocations, now); err != nil {
				return err
			}
		}
		payment = finance.SettlementPayment{EffectiveAt: effectiveAt, Allocations: allocations, ID: id, SettlementID: input.SettlementID, Mode: input.Mode, Amount: amount, ExternalAmount: input.ExternalAmount, OffsetAmount: input.OffsetAmount, Currency: currentDocument.Currency, ExternalReference: input.ExternalReference, PolicyReference: input.PolicyReference, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, Status: "recorded", CreatedAt: now, CreatedBy: actor.ID}
		state.FinanceSettlementPayments = append(state.FinanceSettlementPayments, payment)
		currentDocument.PaidAmount += amount
		currentDocument.ExternalPaid += input.ExternalAmount
		currentDocument.OffsetPaid += input.OffsetAmount
		currentDocument.RemainingAmount = currentDocument.TotalAmount - currentDocument.PaidAmount
		if currentDocument.RemainingAmount == 0 {
			currentDocument.Status = finance.SettlementSettled
		} else {
			currentDocument.Status = finance.SettlementPartial
		}
		currentDocument.Version++
		document = *currentDocument
		return nil
	})
	return payment, document, err
}

func validSettlementKind(kind string) bool {
	return sellerBalanceSettlement(kind) || kind == finance.SettlementKindSellerCommission || kind == finance.SettlementKindInternalCommission
}

func sellerBalanceSettlement(kind string) bool {
	return kind == finance.SettlementKindSellerPayout || kind == finance.SettlementKindSellerRecovery
}

func validSettlementSourceType(sourceType string) bool {
	return sourceType == finance.SettlementSourceSellerRecovery || sourceType == finance.SettlementSourceSellerItem || sourceType == finance.SettlementSourceSellerCommission || sourceType == finance.SettlementSourceInternalCommission || sourceType == finance.SettlementSourceSellerAdjustment || sourceType == finance.SettlementSourceInternalAdjustment
}

func validSettlementPaymentMode(mode string) bool {
	return mode == finance.SettlementPaymentExternal || mode == finance.SettlementPaymentOffset || mode == finance.SettlementPaymentMixed
}

func validateSettlementSource(state *Workspace, kind, partyID string, line FinanceSettlementLineInput, currency string) error {
	switch {
	case kind == finance.SettlementKindSellerPayout && line.SourceType == finance.SettlementSourceSellerItem,
		kind == finance.SettlementKindSellerRecovery && line.SourceType == finance.SettlementSourceSellerRecovery:
		if !slices.ContainsFunc(state.Orders, func(order orders.Order) bool {
			return order.StoreID == partyID && slices.ContainsFunc(order.Items, func(item orders.Item) bool { return item.ID == line.SourceID })
		}) {
			return ErrNotFound
		}
	case kind == finance.SettlementKindSellerCommission && line.SourceType == finance.SettlementSourceSellerCommission:
		index := slices.IndexFunc(state.FinanceCommissionCalculations, func(item finance.CommissionCalculation) bool { return item.ID == line.SourceID })
		if index < 0 {
			return ErrNotFound
		}
		calculation := state.FinanceCommissionCalculations[index]
		if calculation.Status != finance.CommissionAccepted || calculation.StoreID != partyID || calculation.Currency != currency || calculation.CommissionAmount != line.SourceAmount {
			return ErrConflict
		}
	case kind == finance.SettlementKindInternalCommission && line.SourceType == finance.SettlementSourceInternalCommission:
		index := slices.IndexFunc(state.FinanceInternalCommissionCalculations, func(item finance.InternalCommissionCalculation) bool { return item.ID == line.SourceID })
		if index < 0 {
			return ErrNotFound
		}
		calculation := state.FinanceInternalCommissionCalculations[index]
		if calculation.Status != finance.InternalCommissionCalculated || calculation.DebtStatus == finance.InternalCommissionDebtPending || calculation.PersonID != partyID || calculation.Currency != currency || calculation.CommissionAmount != line.SourceAmount {
			return ErrConflict
		}
	case line.SourceType == finance.SettlementSourceSellerAdjustment:
		if kind != finance.SettlementKindSellerCommission {
			return ErrInvalid
		}
		index := slices.IndexFunc(state.FinanceCommissionAdjustments, func(item finance.CommissionAdjustment) bool { return item.ID == line.SourceID })
		if index < 0 || state.FinanceCommissionAdjustments[index].Currency != currency {
			return ErrNotFound
		}
	case line.SourceType == finance.SettlementSourceInternalAdjustment:
		if kind != finance.SettlementKindInternalCommission {
			return ErrInvalid
		}
		index := slices.IndexFunc(state.FinanceInternalCommissionAdjustments, func(item finance.InternalCommissionAdjustment) bool { return item.ID == line.SourceID })
		if index < 0 || state.FinanceInternalCommissionAdjustments[index].PersonID != partyID || state.FinanceInternalCommissionAdjustments[index].Currency != currency {
			return ErrNotFound
		}
	default:
		return ErrInvalid
	}
	return nil
}

func allocatedSettlementSource(state *Workspace, sourceType, sourceID string) int64 {
	var total int64
	for _, document := range state.FinanceSettlementDocuments {
		if document.Status == finance.SettlementCancelled {
			continue
		}
		for _, line := range document.Lines {
			if line.SourceType == sourceType && line.SourceID == sourceID {
				total += line.Amount
			}
		}
	}
	return total
}
