package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

var ErrFinanceOperationSource = errors.New("invalid_finance_operation_source")

type FinanceOperationInput struct {
	SchemaVersion          int       `json:"schema_version"`
	EventID                string    `json:"event_id"`
	EventType              string    `json:"event_type"`
	Source                 string    `json:"source"`
	SourceVersion          int       `json:"source_version"`
	OrderID                string    `json:"order_id,omitempty"`
	PurchaseID             string    `json:"purchase_id,omitempty"`
	ItemID                 string    `json:"item_id,omitempty"`
	StoreID                string    `json:"store_id,omitempty"`
	QuoteID                string    `json:"quote_id,omitempty"`
	PaymentAttemptID       string    `json:"payment_attempt_id,omitempty"`
	TransferID             string    `json:"transfer_id,omitempty"`
	PaymentSource          string    `json:"payment_source,omitempty"`
	GatewayID              string    `json:"gateway_id,omitempty"`
	SubGatewayID           string    `json:"sub_gateway_id,omitempty"`
	Currency               string    `json:"currency,omitempty"`
	Amount                 int64     `json:"amount,omitempty"`
	SaleUnitAmount         int64     `json:"sale_unit_amount,omitempty"`
	PurchaseCostUnitAmount *int64    `json:"purchase_cost_unit_amount,omitempty"`
	Quantity               int       `json:"quantity,omitempty"`
	OccurredAt             time.Time `json:"occurred_at"`
	Replay                 bool      `json:"replay,omitempty"`
}

type FinanceOperationResult struct {
	Operation finance.Operation `json:"operation"`
	Replayed  bool              `json:"replayed"`
}

func (s *Service) IngestFinanceOperation(ctx context.Context, actor identity.User, input FinanceOperationInput) (FinanceOperationResult, error) {
	if !allowsAction(actor, FinanceRecord) {
		return FinanceOperationResult{}, ErrForbidden
	}
	input.EventID = strings.TrimSpace(input.EventID)
	input.Source = strings.TrimSpace(input.Source)
	input.Currency = strings.TrimSpace(input.Currency)
	if err := validateFinanceOperationInput(input); err != nil {
		return FinanceOperationResult{}, err
	}
	fingerprintInput := input
	fingerprintInput.Replay = false
	payload, err := json.Marshal(fingerprintInput)
	if err != nil {
		return FinanceOperationResult{}, ErrInvalid
	}
	hash := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(hash[:])
	result := FinanceOperationResult{}
	err = s.repository.Update(ctx, func(state *Workspace) error {
		for i := range state.FinanceOperations {
			current := &state.FinanceOperations[i]
			if current.EventID != input.EventID {
				continue
			}
			if current.PayloadHash != payloadHash {
				return ErrConflict
			}
			if input.Replay && current.Status == finance.OperationPending {
				refreshFinanceOperation(state, current, input, s.clock.Now())
			}
			if current.EventType == finance.OperationPaymentSucceeded {
				projectGatewayReceivable(state, *current, s.clock.Now())
			}
			if current.EventType == finance.OperationOrderPlaced {
				projectCommissionForOperation(state, *current, actor.ID, input.Replay, s.clock.Now())
				projectInternalCommissionsForOperation(state, *current, actor.ID, input.Replay, s.clock.Now())
			}
			result.Operation = *current
			result.Replayed = true
			return nil
		}

		now := s.clock.Now()
		operation := finance.Operation{
			ID: input.EventID, EventID: input.EventID, EventType: input.EventType,
			Source: input.Source, SchemaVersion: input.SchemaVersion, SourceVersion: input.SourceVersion,
			OrderID: input.OrderID, PurchaseID: input.PurchaseID, ItemID: input.ItemID,
			StoreID: input.StoreID, QuoteID: input.QuoteID, PaymentAttemptID: input.PaymentAttemptID,
			TransferID: input.TransferID, PaymentSource: input.PaymentSource, Currency: input.Currency,
			GatewayID: input.GatewayID, SubGatewayID: input.SubGatewayID,
			Amount: input.Amount, SaleUnitAmount: input.SaleUnitAmount,
			PurchaseCostUnitAmount: input.PurchaseCostUnitAmount, Quantity: input.Quantity,
			Status: finance.OperationAccepted, PayloadHash: payloadHash,
			OccurredAt: input.OccurredAt, ReceivedAt: now,
		}
		if operation.OccurredAt.IsZero() {
			operation.OccurredAt = now
		}
		applyFinanceOperationReferences(state, &operation)
		state.FinanceOperations = append(state.FinanceOperations, operation)
		if operation.EventType == finance.OperationPaymentSucceeded {
			projectGatewayReceivable(state, operation, now)
		}
		if operation.EventType == finance.OperationOrderPlaced {
			projectCommissionForOperation(state, operation, actor.ID, false, now)
			projectInternalCommissionsForOperation(state, operation, actor.ID, false, now)
		}
		result.Operation = operation
		return nil
	})
	return result, err
}

func projectCommissionForOperation(state *Workspace, operation finance.Operation, createdBy string, replay bool, now time.Time) {
	if operation.EventType != finance.OperationOrderPlaced {
		return
	}
	saleAmount := int64(0)
	if operation.SaleUnitAmount == 0 {
		saleAmount = operation.Amount
	}
	payload := FinanceCommissionCalculationInput{
		SchemaVersion:          operation.SchemaVersion,
		EventID:                operation.EventID,
		Source:                 operation.Source,
		SourceVersion:          operation.SourceVersion,
		OrderID:                operation.OrderID,
		PurchaseID:             operation.PurchaseID,
		ItemID:                 operation.ItemID,
		StoreID:                operation.StoreID,
		Currency:               operation.Currency,
		SaleUnitAmount:         operation.SaleUnitAmount,
		SaleAmount:             saleAmount,
		Quantity:               operation.Quantity,
		PurchaseCostUnitAmount: operation.PurchaseCostUnitAmount,
		OccurredAt:             operation.OccurredAt,
		Replay:                 replay,
	}
	fingerprintInput := payload
	fingerprintInput.Replay = false
	encoded, err := json.Marshal(fingerprintInput)
	if err != nil {
		return
	}
	hash := sha256.Sum256(encoded)
	payloadHash := hex.EncodeToString(hash[:])
	index := slices.IndexFunc(state.FinanceCommissionCalculations, func(item finance.CommissionCalculation) bool {
		return item.EventID == operation.EventID || item.PurchaseID != "" && item.PurchaseID == operation.PurchaseID && item.ItemID == operation.ItemID
	})
	if index >= 0 {
		if replay && state.FinanceCommissionCalculations[index].Status == finance.CommissionException && state.FinanceCommissionCalculations[index].PayloadHash == payloadHash {
			state.FinanceCommissionCalculations[index] = buildCommissionCalculation(*state, payload, createdBy, state.FinanceCommissionCalculations[index].ID, payloadHash, now)
		}
		return
	}
	state.FinanceCommissionCalculations = append(state.FinanceCommissionCalculations, buildCommissionCalculation(*state, payload, createdBy, "commission:"+operation.EventID, payloadHash, now))
}

func projectInternalCommissionsForOperation(state *Workspace, operation finance.Operation, createdBy string, replay bool, now time.Time) {
	if operation.EventType != finance.OperationOrderPlaced {
		return
	}
	sellerIndex := slices.IndexFunc(state.FinanceCommissionCalculations, func(item finance.CommissionCalculation) bool {
		return item.EventID == operation.EventID || item.PurchaseID != "" && item.PurchaseID == operation.PurchaseID && item.ItemID == operation.ItemID
	})
	if sellerIndex < 0 {
		return
	}
	sellerCalculation := state.FinanceCommissionCalculations[sellerIndex]
	at := operation.OccurredAt
	if at.IsZero() {
		at = now
	}
	roles := map[string]bool{}
	for _, assignment := range state.FinanceInternalCommissionAssignments {
		if assignment.Active && assignment.StoreID == sellerCalculation.StoreID && assignment.CategoryID == sellerCalculation.CategoryID && !at.Before(assignment.ValidFrom) && (assignment.ValidTo == nil || at.Before(*assignment.ValidTo)) {
			roles[assignment.Role] = true
		}
	}
	for role := range roles {
		input := FinanceInternalCommissionCalculationInput{
			SchemaVersion:           operation.SchemaVersion,
			EventID:                 operation.EventID + ":internal:" + role,
			Source:                  operation.Source,
			SourceVersion:           operation.SourceVersion,
			CommissionCalculationID: sellerCalculation.ID,
			OrderID:                 sellerCalculation.OrderID,
			PurchaseID:              sellerCalculation.PurchaseID,
			ItemID:                  sellerCalculation.ItemID,
			StoreID:                 sellerCalculation.StoreID,
			CategoryID:              sellerCalculation.CategoryID,
			Role:                    role,
			Currency:                sellerCalculation.Currency,
			SaleUnitAmount:          sellerCalculation.SaleUnitAmount,
			Quantity:                sellerCalculation.Quantity,
			BaseAmount:              sellerCalculation.BaseAmount,
			OccurredAt:              at,
			Replay:                  replay,
		}
		fingerprintInput := input
		fingerprintInput.Replay = false
		fingerprint, err := internalCommissionFingerprint(struct {
			Input FinanceInternalCommissionCalculationInput `json:"input"`
		}{Input: fingerprintInput})
		if err != nil {
			continue
		}
		index := slices.IndexFunc(state.FinanceInternalCommissionCalculations, func(item finance.InternalCommissionCalculation) bool { return item.EventID == input.EventID })
		if index >= 0 {
			if replay && state.FinanceInternalCommissionCalculations[index].Status == finance.InternalCommissionException && state.FinanceInternalCommissionCalculations[index].PayloadHash == fingerprint {
				state.FinanceInternalCommissionCalculations[index] = buildInternalCommissionCalculation(*state, input, createdBy, state.FinanceInternalCommissionCalculations[index].ID, fingerprint, now)
			}
			continue
		}
		state.FinanceInternalCommissionCalculations = append(state.FinanceInternalCommissionCalculations, buildInternalCommissionCalculation(*state, input, createdBy, "internal-commission:"+input.EventID, fingerprint, now))
	}
}

func validateFinanceOperationInput(input FinanceOperationInput) error {
	if input.Source != "cherriva" {
		return ErrFinanceOperationSource
	}
	if input.SchemaVersion != 1 || input.SourceVersion < 1 || !validFinanceOperationType(input.EventType) {
		return ErrInvalid
	}
	if !textBound(strings.TrimSpace(input.EventID), 128) || strings.TrimSpace(input.EventID) == "" || !textBound(strings.TrimSpace(input.Currency), 12) || strings.TrimSpace(input.Currency) == "" {
		return ErrInvalid
	}
	if input.Amount < 0 || input.SaleUnitAmount < 0 || input.Quantity < 0 {
		return ErrInvalid
	}
	if input.PurchaseCostUnitAmount != nil && *input.PurchaseCostUnitAmount < 0 {
		return ErrInvalid
	}
	return nil
}

func validFinanceOperationType(value string) bool {
	return slices.Contains([]string{
		finance.OperationOrderPlaced,
		finance.OperationOrderCancelled,
		finance.OperationPaymentSucceeded,
		finance.OperationPaymentFailed,
		finance.OperationRefundCreated,
		finance.OperationReplacementLinked,
	}, value)
}

func applyFinanceOperationReferences(state *Workspace, operation *finance.Operation) {
	missing := []string{}
	commerceStateValue := commerceState(state)
	if operation.OrderID == "" {
		missing = append(missing, "order_id")
	} else {
		found := false
		for _, order := range state.Orders {
			if order.ID != operation.OrderID {
				continue
			}
			found = true
			if operation.PurchaseID == "" {
				operation.PurchaseID = order.PurchaseID
			} else if operation.PurchaseID != order.PurchaseID {
				missing = append(missing, "purchase_id_mismatch")
			}
			if operation.StoreID == "" {
				operation.StoreID = order.StoreID
			} else if operation.StoreID != order.StoreID {
				missing = append(missing, "store_id_mismatch")
			}
			if operation.ItemID != "" {
				itemIndex := slices.IndexFunc(order.Items, func(item orders.Item) bool { return item.ID == operation.ItemID })
				if itemIndex < 0 {
					missing = append(missing, "item_id")
				} else if operation.SaleUnitAmount > 0 {
					expected := order.Items[itemIndex].UnitPrice
					if line, ok := commissionQuoteLine(*state, order, order.Items[itemIndex]); ok {
						expected = int64(line.UnitPrice)
						if line.CashUnitPrice != nil {
							expected = int64(*line.CashUnitPrice)
						}
					}
					if operation.SaleUnitAmount != expected {
						missing = append(missing, "sale_unit_amount_mismatch")
					}
				}
			}
			break
		}
		if !found {
			missing = append(missing, "order_id")
		}
	}
	if operation.PurchaseID == "" {
		missing = append(missing, "purchase_id")
	} else if !slices.ContainsFunc(commerceStateValue.Purchases, func(p commerce.Purchase) bool { return p.ID == operation.PurchaseID }) {
		missing = append(missing, "purchase_id")
	}
	if operation.QuoteID != "" && !slices.ContainsFunc(commerceStateValue.Quotes, func(q commerce.Quote) bool { return q.ID == operation.QuoteID }) {
		missing = append(missing, "quote_id")
	}
	if operation.TransferID != "" && !slices.ContainsFunc(state.Transfers, func(transfer finance.Transfer) bool { return transfer.ID == operation.TransferID }) {
		missing = append(missing, "transfer_id")
	}
	switch operation.EventType {
	case finance.OperationPaymentSucceeded, finance.OperationPaymentFailed:
		attemptIndex := slices.IndexFunc(commerceStateValue.PaymentAttempts, func(attempt commerce.PaymentAttempt) bool { return attempt.ID == operation.PaymentAttemptID })
		if operation.PaymentAttemptID == "" || attemptIndex < 0 {
			missing = append(missing, "payment_attempt_id")
		} else if operation.PurchaseID != "" && commerceStateValue.PaymentAttempts[attemptIndex].PurchaseID != operation.PurchaseID {
			missing = append(missing, "payment_attempt_purchase_mismatch")
		}
	case finance.OperationRefundCreated, finance.OperationReplacementLinked:
		if operation.ItemID == "" {
			missing = append(missing, "item_id")
		}
	}
	if operation.StoreID == "" {
		missing = append(missing, "store_id")
	}
	if len(missing) > 0 {
		operation.Status = finance.OperationPending
		operation.ExceptionCode = "missing_reference:" + strings.Join(slices.Compact(missing), ",")
	}
}

func refreshFinanceOperation(state *Workspace, operation *finance.Operation, input FinanceOperationInput, now time.Time) {
	operation.Status = finance.OperationAccepted
	operation.ExceptionCode = ""
	operation.ReceivedAt = now
	applyFinanceOperationReferences(state, operation)
}
