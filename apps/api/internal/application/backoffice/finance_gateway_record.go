package backoffice

import (
	"slices"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
)

func recordVerifiedGatewayFinance(workspace *Workspace, attempt *commerce.PaymentAttempt, at time.Time) {
	gateway := attempt.Gateway
	if gateway == nil || attempt.Amount <= 0 || gateway.SimulationResult != "" || gateway.Connection.Values["environment"] == "sandbox" || gateway.Connection.Values["environment"] == digipaySimulation {
		return
	}
	if slices.ContainsFunc(workspace.FinanceOperations, func(op finance.Operation) bool {
		return op.EventType == finance.OperationPaymentSucceeded && op.PaymentAttemptID == attempt.ID
	}) {
		return
	}
	gatewayID := gateway.Connection.ID
	if gatewayID == "" {
		gatewayID = gateway.Provider
	}
	id := "verified-gateway:" + attempt.ID
	operation := finance.Operation{ID: id, EventID: id, EventType: finance.OperationPaymentSucceeded,
		Source: "cherriva", SchemaVersion: 1, SourceVersion: 1, PurchaseID: attempt.PurchaseID, QuoteID: attempt.QuoteID,
		PaymentAttemptID: attempt.ID, PaymentSource: "gateway", GatewayID: gatewayID, SubGatewayID: gateway.Plan,
		Currency: "IRR", Amount: int64(attempt.Amount + gateway.Markup), OccurredAt: at, ReceivedAt: at, Status: finance.OperationAccepted}
	if purchase := findPurchase(commerceState(workspace), attempt.PurchaseID); purchase != nil && len(purchase.OrderIDs) == 1 {
		operation.OrderID = purchase.OrderIDs[0]
		for _, order := range workspace.Orders {
			if order.ID == operation.OrderID {
				operation.StoreID = order.StoreID
				break
			}
		}
	}
	workspace.FinanceOperations = append(workspace.FinanceOperations, operation)
	projectGatewayReceivable(workspace, operation, at)
}
