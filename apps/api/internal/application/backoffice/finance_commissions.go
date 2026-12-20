package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

type FinanceCommissionRateInput struct {
	CategoryID     string     `json:"category_id"`
	RateBPS        int64      `json:"rate_bps"`
	ValidFrom      time.Time  `json:"valid_from"`
	ValidTo        *time.Time `json:"valid_to,omitempty"`
	IdempotencyKey string     `json:"idempotency_key"`
}

type FinanceCommissionCalculationInput struct {
	SchemaVersion          int       `json:"schema_version"`
	EventID                string    `json:"event_id"`
	Source                 string    `json:"source"`
	SourceVersion          int       `json:"source_version"`
	OrderID                string    `json:"order_id"`
	PurchaseID             string    `json:"purchase_id,omitempty"`
	ItemID                 string    `json:"item_id"`
	StoreID                string    `json:"store_id,omitempty"`
	CategoryID             string    `json:"category_id,omitempty"`
	Currency               string    `json:"currency"`
	SaleUnitAmount         int64     `json:"sale_unit_amount,omitempty"`
	SaleAmount             int64     `json:"sale_amount,omitempty"`
	Quantity               int       `json:"quantity,omitempty"`
	PurchaseCostUnitAmount *int64    `json:"purchase_cost_unit_amount,omitempty"`
	OccurredAt             time.Time `json:"occurred_at"`
	Replay                 bool      `json:"replay,omitempty"`
}

type FinanceCommissionCalculationResult struct {
	Calculation finance.CommissionCalculation `json:"calculation"`
	Replayed    bool                          `json:"replayed"`
}

type FinanceCommissionAdjustmentInput struct {
	CalculationID  string `json:"calculation_id"`
	OrderID        string `json:"order_id"`
	ItemID         string `json:"item_id"`
	Kind           string `json:"kind"`
	Amount         int64  `json:"amount"`
	Quantity       int    `json:"quantity"`
	Currency       string `json:"currency"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key"`
}

type FinanceCommissionsView struct {
	Rates        []finance.CommissionRate        `json:"rates"`
	Calculations []finance.CommissionCalculation `json:"calculations"`
	Adjustments  []finance.CommissionAdjustment  `json:"adjustments"`
}

func (s *Service) CreateCommissionRate(ctx context.Context, actor identity.User, input FinanceCommissionRateInput) (finance.CommissionRate, error) {
	input.CategoryID = strings.TrimSpace(input.CategoryID)
	if input.CategoryID == "" || !textBound(input.CategoryID, 160) || input.RateBPS < 0 || input.RateBPS > 10000 || input.ValidFrom.IsZero() || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || (input.ValidTo != nil && !input.ValidFrom.Before(*input.ValidTo)) {
		return finance.CommissionRate{}, ErrInvalid
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return finance.CommissionRate{}, ErrInvalid
	}
	hash := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(hash[:])
	id, err := s.identifiers.Token()
	if err != nil {
		return finance.CommissionRate{}, err
	}
	rate := finance.CommissionRate{ID: id, CategoryID: input.CategoryID, RateBPS: input.RateBPS, ValidFrom: input.ValidFrom, ValidTo: input.ValidTo, Active: true, IdempotencyKey: input.IdempotencyKey, Fingerprint: fingerprint, Version: 1, CreatedAt: s.clock.Now(), CreatedBy: actor.ID}
	err = s.repository.Update(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceCommissionRates {
			if existing.IdempotencyKey == input.IdempotencyKey {
				if existing.Fingerprint != fingerprint {
					return ErrConflict
				}
				rate = existing
				return nil
			}
			if existing.CategoryID == input.CategoryID && existing.Active && commissionRateRangesOverlap(existing.ValidFrom, existing.ValidTo, input.ValidFrom, input.ValidTo) {
				return ErrConflict
			}
			if existing.CategoryID == input.CategoryID && existing.Version >= rate.Version {
				rate.Version = existing.Version + 1
			}
		}
		rate.CreatedAt = s.clock.Now()
		state.FinanceCommissionRates = append(state.FinanceCommissionRates, rate)
		return nil
	})
	return rate, err
}

func (s *Service) ReadCommissionRates(ctx context.Context, actor identity.User) ([]finance.CommissionRate, error) {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return nil, ErrForbidden
	}
	return slices.Clone(state.FinanceCommissionRates), nil
}

func (s *Service) ReadFinanceCommissions(ctx context.Context, actor identity.User) (FinanceCommissionsView, error) {
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return FinanceCommissionsView{}, err
	}
	current, err := currentActor(state, actor)
	if err != nil || !allowsAction(current, FinanceRead) {
		return FinanceCommissionsView{}, ErrForbidden
	}
	return FinanceCommissionsView{
		Rates: slices.Clone(state.FinanceCommissionRates), Calculations: slices.Clone(state.FinanceCommissionCalculations), Adjustments: slices.Clone(state.FinanceCommissionAdjustments),
	}, nil
}

func (s *Service) CalculateCommission(ctx context.Context, actor identity.User, input FinanceCommissionCalculationInput) (FinanceCommissionCalculationResult, error) {
	if err := authorizeFinanceRecord(s, ctx, actor); err != nil {
		return FinanceCommissionCalculationResult{}, err
	}
	input.EventID, input.Source, input.OrderID, input.PurchaseID, input.ItemID = strings.TrimSpace(input.EventID), strings.TrimSpace(input.Source), strings.TrimSpace(input.OrderID), strings.TrimSpace(input.PurchaseID), strings.TrimSpace(input.ItemID)
	input.StoreID, input.CategoryID, input.Currency = strings.TrimSpace(input.StoreID), strings.TrimSpace(input.CategoryID), strings.TrimSpace(input.Currency)
	if input.SchemaVersion != 1 || input.Source != "cherriva" || input.SourceVersion < 1 || input.EventID == "" || !textBound(input.EventID, 128) || input.SaleUnitAmount < 0 || input.SaleAmount < 0 || input.Quantity < 0 || (input.PurchaseCostUnitAmount != nil && *input.PurchaseCostUnitAmount < 0) {
		return FinanceCommissionCalculationResult{}, ErrInvalid
	}
	fingerprintInput := input
	fingerprintInput.Replay = false
	payload, err := json.Marshal(fingerprintInput)
	if err != nil {
		return FinanceCommissionCalculationResult{}, ErrInvalid
	}
	hash := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(hash[:])
	result := FinanceCommissionCalculationResult{}
	err = s.repository.Update(ctx, func(state *Workspace) error {
		index := slices.IndexFunc(state.FinanceCommissionCalculations, func(item finance.CommissionCalculation) bool { return item.EventID == input.EventID })
		if index >= 0 {
			current := &state.FinanceCommissionCalculations[index]
			if current.PayloadHash != payloadHash {
				return ErrConflict
			}
			if input.Replay && current.Status == finance.CommissionException {
				replayInput := input
				if replayInput.OccurredAt.IsZero() {
					replayInput.OccurredAt = current.OccurredAt
				}
				updated := buildCommissionCalculation(*state, replayInput, actor.ID, current.ID, payloadHash, s.clock.Now())
				state.FinanceCommissionCalculations[index] = updated
				current = &state.FinanceCommissionCalculations[index]
			}
			result.Calculation, result.Replayed = *current, true
			return nil
		}
		now := s.clock.Now()
		calculation := buildCommissionCalculation(*state, input, actor.ID, "commission:"+input.EventID, payloadHash, now)
		state.FinanceCommissionCalculations = append(state.FinanceCommissionCalculations, calculation)
		result.Calculation = calculation
		return nil
	})
	return result, err
}

func (s *Service) RecordCommissionAdjustment(ctx context.Context, actor identity.User, input FinanceCommissionAdjustmentInput) (finance.CommissionAdjustment, error) {
	input.CalculationID, input.OrderID, input.ItemID, input.Kind, input.Currency, input.Reason, input.IdempotencyKey = strings.TrimSpace(input.CalculationID), strings.TrimSpace(input.OrderID), strings.TrimSpace(input.ItemID), strings.TrimSpace(input.Kind), strings.TrimSpace(input.Currency), strings.TrimSpace(input.Reason), strings.TrimSpace(input.IdempotencyKey)
	if input.CalculationID == "" || input.OrderID == "" || input.ItemID == "" || (input.Kind != finance.CommissionAdjustmentCancellation && input.Kind != finance.CommissionAdjustmentReturn) || input.Quantity <= 0 || input.Currency == "" || input.Reason == "" || input.IdempotencyKey == "" || len(input.IdempotencyKey) > 128 || !textBound(input.Reason, 1000) {
		return finance.CommissionAdjustment{}, ErrInvalid
	}
	var result finance.CommissionAdjustment
	err := s.repository.Update(ctx, func(state *Workspace) error {
		current, e := currentActor(*state, actor)
		if e != nil || !allowsAction(current, FinanceRecord) {
			return ErrForbidden
		}
		for _, existing := range state.FinanceCommissionAdjustments {
			if existing.IdempotencyKey != input.IdempotencyKey {
				continue
			}
			if existing.CalculationID != input.CalculationID || existing.OrderID != input.OrderID || existing.ItemID != input.ItemID || existing.Kind != input.Kind || existing.Amount != input.Amount || existing.Quantity != input.Quantity || existing.Currency != input.Currency || existing.Reason != input.Reason {
				return ErrConflict
			}
			result = existing
			return nil
		}
		if !slices.ContainsFunc(state.FinanceCommissionCalculations, func(item finance.CommissionCalculation) bool {
			return item.ID == input.CalculationID && item.OrderID == input.OrderID && item.ItemID == input.ItemID
		}) {
			return ErrNotFound
		}
		id, e := s.identifiers.Token()
		if e != nil {
			return e
		}
		result = finance.CommissionAdjustment{ID: id, CalculationID: input.CalculationID, OrderID: input.OrderID, ItemID: input.ItemID, Kind: input.Kind, Amount: input.Amount, Quantity: input.Quantity, Currency: input.Currency, Reason: input.Reason, IdempotencyKey: input.IdempotencyKey, CreatedAt: s.clock.Now(), CreatedBy: actor.ID}
		state.FinanceCommissionAdjustments = append(state.FinanceCommissionAdjustments, result)
		return nil
	})
	return result, err
}

func buildCommissionCalculation(state Workspace, input FinanceCommissionCalculationInput, createdBy, id, payloadHash string, now time.Time) finance.CommissionCalculation {
	calculation := finance.CommissionCalculation{ID: id, EventID: input.EventID, Source: input.Source, SourceVersion: input.SourceVersion, OrderID: input.OrderID, PurchaseID: input.PurchaseID, ItemID: input.ItemID, StoreID: input.StoreID, CategoryID: input.CategoryID, Currency: input.Currency, SaleUnitAmount: input.SaleUnitAmount, SaleAmount: input.SaleAmount, Quantity: input.Quantity, PurchaseCostUnitAmount: input.PurchaseCostUnitAmount, Status: finance.CommissionException, PayloadHash: payloadHash, OccurredAt: input.OccurredAt, CalculatedAt: now, CreatedBy: createdBy}
	if calculation.OccurredAt.IsZero() {
		calculation.OccurredAt = now
	}
	setCommissionException := func(code string) finance.CommissionCalculation {
		calculation.Status, calculation.ExceptionCode, calculation.CommissionAmount = finance.CommissionException, code, 0
		return calculation
	}
	if calculation.OrderID == "" {
		return setCommissionException("missing_order_id")
	}
	orderIndex := slices.IndexFunc(state.Orders, func(order orders.Order) bool { return order.ID == calculation.OrderID })
	if orderIndex < 0 {
		return setCommissionException("missing_order_id")
	}
	order := state.Orders[orderIndex]
	if calculation.PurchaseID == "" {
		calculation.PurchaseID = order.PurchaseID
	} else if calculation.PurchaseID != order.PurchaseID {
		return setCommissionException("purchase_id_mismatch")
	}
	if calculation.PurchaseID == "" || !slices.ContainsFunc(commerceState(&state).Purchases, func(purchase commerce.Purchase) bool { return purchase.ID == calculation.PurchaseID }) {
		return setCommissionException("missing_purchase_id")
	}
	if calculation.StoreID == "" {
		calculation.StoreID = order.StoreID
	} else if calculation.StoreID != order.StoreID {
		return setCommissionException("store_id_mismatch")
	}
	itemIndex := slices.IndexFunc(order.Items, func(item orders.Item) bool { return item.ID == calculation.ItemID })
	if calculation.ItemID == "" || itemIndex < 0 {
		return setCommissionException("missing_item_id")
	}
	item := order.Items[itemIndex]
	line, foundLine := commissionQuoteLine(state, order, item)
	if foundLine {
		calculation.SaleUnitAmount = int64(line.UnitPrice)
		if line.CashUnitPrice != nil {
			calculation.SaleUnitAmount = int64(*line.CashUnitPrice)
		}
		calculation.Quantity = line.Quantity
		if input.SaleUnitAmount > 0 && input.SaleUnitAmount != calculation.SaleUnitAmount {
			return setCommissionException("sale_unit_amount_mismatch")
		}
		if input.Quantity > 0 && input.Quantity != calculation.Quantity {
			return setCommissionException("quantity_mismatch")
		}
	} else {
		if calculation.Quantity == 0 {
			calculation.Quantity = item.Quantity
		}
		if calculation.SaleUnitAmount == 0 && calculation.SaleAmount > 0 {
			if calculation.Quantity <= 0 || calculation.SaleAmount%int64(calculation.Quantity) != 0 {
				return setCommissionException("invalid_sale_snapshot")
			}
			calculation.SaleUnitAmount = calculation.SaleAmount / int64(calculation.Quantity)
		}
		if calculation.SaleUnitAmount == 0 {
			return setCommissionException("missing_sale_snapshot")
		}
	}
	derivedCategory := ""
	for _, product := range state.Products {
		if product.ID == item.ProductID {
			derivedCategory = product.CategoryID
			break
		}
	}
	if calculation.CategoryID == "" {
		calculation.CategoryID = derivedCategory
	} else if derivedCategory != "" && calculation.CategoryID != derivedCategory {
		return setCommissionException("category_id_mismatch")
	}
	if calculation.CategoryID == "" {
		return setCommissionException("missing_category_id")
	}
	if calculation.Currency == "" {
		return setCommissionException("missing_currency")
	}
	if calculation.SaleUnitAmount <= 0 || calculation.Quantity <= 0 {
		return setCommissionException("invalid_sale_snapshot")
	}
	base, ok := commissionProduct(calculation.SaleUnitAmount, calculation.Quantity)
	if !ok {
		return setCommissionException("amount_overflow")
	}
	if foundLine {
		commerceValue := commerceState(&state)
		if purchase := findPurchase(commerceValue, order.PurchaseID); purchase != nil {
			if quote := findQuote(commerceValue, purchase.QuoteID); quote != nil {
				for unit := 0; unit < line.Quantity; unit++ {
					discount, _, _ := refundDiscount(quote, fmt.Sprintf("item:%s:%03d", line.OfferID, unit))
					base -= min(max(0, int64(discount)), calculation.SaleUnitAmount)
				}
			}
		}
	}
	if calculation.SaleAmount > 0 && calculation.SaleAmount != base {
		return setCommissionException("sale_amount_mismatch")
	}
	calculation.BaseAmount = base
	calculation.SaleAmount = base
	if profile := commissionProfileAt(state.FinanceCommissionProfiles, calculation.StoreID, calculation.OccurredAt); profile != nil {
		calculation.ProfileID, calculation.ProfileVersion = profile.ID, profile.Version
		var grossMarkup int64
		if foundLine && line.CashUnitPrice != nil && line.UnitPrice > *line.CashUnitPrice {
			grossMarkup, ok = commissionProduct(int64(line.UnitPrice-*line.CashUnitPrice), line.Quantity)
			if !ok {
				return setCommissionException("amount_overflow")
			}
		}
		components, subtotal := commissionComponents(*profile, calculation.CategoryID, base, grossMarkup, state.Categories)
		calculation.Components, calculation.CommissionAmount = components, subtotal
		calculation.Status, calculation.ExceptionCode = finance.CommissionAccepted, ""
		return calculation
	}
	rate := applicableCommissionRate(state.FinanceCommissionRates, calculation.CategoryID, calculation.OccurredAt)
	if rate == nil {
		return setCommissionException("missing_commission_rate")
	}
	calculation.RateID, calculation.RateVersion, calculation.RateBPS = rate.ID, rate.Version, rate.RateBPS
	calculation.CommissionAmount = calculateCommissionAmount(base, rate.RateBPS)
	calculation.Status, calculation.ExceptionCode = finance.CommissionAccepted, ""
	return calculation
}

func commissionQuoteLine(state Workspace, order orders.Order, item orders.Item) (commerce.LineSnapshot, bool) {
	commerceValue := commerceState(&state)
	purchase := slices.IndexFunc(commerceValue.Purchases, func(value commerce.Purchase) bool { return value.ID == order.PurchaseID })
	if purchase < 0 {
		return commerce.LineSnapshot{}, false
	}
	quoteIndex := slices.IndexFunc(commerceValue.Quotes, func(value commerce.Quote) bool { return value.ID == commerceValue.Purchases[purchase].QuoteID })
	if quoteIndex < 0 {
		return commerce.LineSnapshot{}, false
	}
	quote := commerceValue.Quotes[quoteIndex]
	if suffix := strings.LastIndex(item.ID, ":"); suffix >= 0 {
		if index, err := strconv.Atoi(item.ID[suffix+1:]); err == nil && index >= 0 && index < len(quote.Lines) {
			line := quote.Lines[index]
			if line.OfferID == item.OfferID || line.ProductID == item.ProductID {
				return line, true
			}
		}
	}
	for _, line := range quote.Lines {
		if line.OfferID == item.OfferID && line.ProductID == item.ProductID && (line.VariantID == "" || line.VariantID == item.VariantID) {
			return line, true
		}
	}
	return commerce.LineSnapshot{}, false
}

func applicableCommissionRate(rates []finance.CommissionRate, categoryID string, at time.Time) *finance.CommissionRate {
	var selected *finance.CommissionRate
	for i := range rates {
		rate := &rates[i]
		if !rate.Active || rate.CategoryID != categoryID || at.Before(rate.ValidFrom) || rate.ValidTo != nil && !at.Before(*rate.ValidTo) {
			continue
		}
		if selected == nil || rate.Version > selected.Version {
			selected = rate
		}
	}
	return selected
}

func commissionRateRangesOverlap(fromA time.Time, untilA *time.Time, fromB time.Time, untilB *time.Time) bool {
	if untilA != nil && !fromB.Before(*untilA) || untilB != nil && !fromA.Before(*untilB) {
		return false
	}
	return true
}

func commissionProduct(unit int64, quantity int) (int64, bool) {
	if quantity <= 0 || unit < 0 || unit != 0 && int64(quantity) > math.MaxInt64/unit {
		return 0, false
	}
	return unit * int64(quantity), true
}

func calculateCommissionAmount(base, bps int64) int64 {
	return (base/10000)*bps + ((base%10000)*bps)/10000
}
