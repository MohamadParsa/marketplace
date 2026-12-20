package backoffice

import (
	"fmt"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

type FinanceOrderBalance struct {
	purchaseID          string
	ConfirmedAt         *time.Time `json:"-"`
	ID                  string     `json:"id"`
	OrderID             string     `json:"order_id"`
	OrderNumber         string     `json:"order_number,omitempty"`
	ItemID              string     `json:"item_id"`
	ItemName            string     `json:"item_name"`
	StoreID             string     `json:"store_id"`
	StoreName           string     `json:"store_name,omitempty"`
	CustomerPaidForItem int64      `json:"customer_paid_for_item"`
	Gross               int64      `json:"gross"`
	SellerDiscount      int64      `json:"seller_discount"`
	MarketplaceDiscount int64      `json:"marketplace_discount"`
	Returns             int64      `json:"returns"`
	Commission          int64      `json:"commission"`
	Entitlement         int64      `json:"entitlement"`
	Paid                int64      `json:"paid"`
	Offset              int64      `json:"offset"`
	Remaining           int64      `json:"remaining"`
	RecoveryAvailable   int64      `json:"recovery_available"`
	Overpaid            int64      `json:"overpaid"`
	Reserved            int64      `json:"reserved"`
	Available           int64      `json:"available"`
	PolicyVersion       int        `json:"policy_version,omitempty"`
	DueAt               *time.Time `json:"due_at,omitempty"`
	Status              string     `json:"status"`
	PlacedAt            time.Time  `json:"placed_at"`
}

type financeOrderIndex struct {
	commerce         *commerce.State
	purchases        map[string]commerce.Purchase
	quotes           map[string]commerce.Quote
	attempts         map[string][]commerce.PaymentAttempt
	refunds          map[string][]commerce.RefundAdjustment
	commissions      map[string]int64
	paid             map[string]finance.PaymentAllocation
	recovered        map[string]int64
	recoveryReserved map[string]int64
	reserved         map[string]int64
	receivables      map[string]finance.GatewayReceivable
	reconciled       map[string]int64
	receiptDates     map[string]time.Time
	names            map[string]string
}

func newFinanceOrderIndex(state Workspace, asOf time.Time) financeOrderIndex {
	index := financeOrderIndex{commerce: commerceState(&state), purchases: map[string]commerce.Purchase{},
		quotes: map[string]commerce.Quote{}, attempts: map[string][]commerce.PaymentAttempt{},
		refunds: map[string][]commerce.RefundAdjustment{}, commissions: map[string]int64{},
		paid: map[string]finance.PaymentAllocation{}, reserved: map[string]int64{}, recovered: map[string]int64{}, recoveryReserved: map[string]int64{},
		receivables: map[string]finance.GatewayReceivable{}, reconciled: map[string]int64{},
		receiptDates: map[string]time.Time{}, names: map[string]string{}}
	for _, purchase := range index.commerce.Purchases {
		index.purchases[purchase.ID] = purchase
	}
	for _, quote := range index.commerce.Quotes {
		index.quotes[quote.ID] = quote
	}
	for _, attempt := range index.commerce.PaymentAttempts {
		if attempt.Gateway != nil && attempt.Gateway.VerifiedAt != nil && attempt.PurchaseID != "" {
			index.attempts[attempt.PurchaseID] = append(index.attempts[attempt.PurchaseID], attempt)
		}
	}
	for _, refund := range index.commerce.OrderRefunds {
		if !refund.At.IsZero() && refund.At.Before(asOf) {
			for _, adjustment := range refund.Adjustments {
				index.refunds[adjustment.ItemID] = append(index.refunds[adjustment.ItemID], adjustment)
			}
		}
	}
	for _, commission := range state.FinanceCommissionCalculations {
		if commission.Status == finance.CommissionAccepted && commission.OccurredAt.Before(asOf) {
			index.commissions[commission.ItemID] += commission.CommissionAmount
		}
	}
	for _, receivable := range state.FinanceReceivables {
		index.receivables[receivable.PaymentAttemptID] = receivable
	}
	statementDates := map[string]time.Time{}
	for _, row := range state.FinanceStatementRows {
		statementDates[row.ID] = row.EffectiveAt
	}
	for _, allocation := range state.FinanceReconciliationAllocations {
		if allocation.CancelledAt != nil && allocation.CancelledAt.Before(asOf) {
			continue
		}
		day := statementDates[allocation.StatementRowID]
		if !day.IsZero() && day.Before(asOf) {
			index.reconciled[allocation.ReceivableID] += allocation.Amount
			if day.After(index.receiptDates[allocation.ReceivableID]) {
				index.receiptDates[allocation.ReceivableID] = day
			}
		}
	}
	for _, store := range state.Stores {
		index.names[store.ID] = store.Name
	}
	lines := map[string]finance.SettlementLine{}
	for _, document := range state.FinanceSettlementDocuments {
		if !sellerBalanceSettlement(document.Kind) || !document.CreatedAt.Before(asOf) ||
			(document.CancelledAt != nil && document.CancelledAt.Before(asOf)) {
			continue
		}
		for _, line := range document.Lines {
			lines[line.ID] = line
			if document.Kind == finance.SettlementKindSellerRecovery {
				index.recoveryReserved[line.SourceID] += line.Amount
			} else {
				index.reserved[line.SourceID] += line.Amount
			}
		}
	}
	for _, payment := range state.FinanceSettlementPayments {
		if !settlementPaymentDate(payment).Before(asOf) {
			continue
		}
		for _, allocation := range payment.Allocations {
			if line, ok := lines[allocation.LineID]; ok {
				if line.SourceType == finance.SettlementSourceSellerRecovery {
					index.recovered[line.SourceID] += allocation.ExternalAmount + allocation.OffsetAmount
					continue
				}
				total := index.paid[line.SourceID]
				total.ExternalAmount += allocation.ExternalAmount
				total.OffsetAmount += allocation.OffsetAmount
				index.paid[line.SourceID] = total
			}
		}
	}
	return index
}

func firstFinanceName(preferred, fallback string) string {
	if preferred != "" {
		return preferred
	}
	return fallback
}

func settlementPaymentDate(payment finance.SettlementPayment) time.Time {
	if !payment.EffectiveAt.IsZero() {
		return payment.EffectiveAt
	}
	return payment.CreatedAt
}

func financeOrderQuoteLine(quote commerce.Quote, order orders.Order, item orders.Item) (commerce.LineSnapshot, bool) {
	for _, line := range quote.Lines {
		if line.OfferID == item.OfferID && line.ProductID == item.ProductID && line.StoreID == order.StoreID && line.Quantity == item.Quantity {
			return line, true
		}
	}
	return commerce.LineSnapshot{}, false
}

func financeOrderItemAmounts(row *FinanceOrderBalance, quote commerce.Quote, line commerce.LineSnapshot, refunds []commerce.RefundAdjustment) bool {
	unit := line.UnitPrice
	if line.CashUnitPrice != nil {
		unit = *line.CashUnitPrice
	}
	gross, grossOK := commissionProduct(int64(unit), line.Quantity)
	charged, chargedOK := commissionProduct(int64(line.UnitPrice), line.Quantity)
	if !grossOK || !chargedOK {
		return false
	}
	row.Gross, row.CustomerPaidForItem = gross, charged
	units := make([]int64, line.Quantity)
	for index := range units {
		_, platform, seller := refundDiscount(&quote, fmt.Sprintf("item:%s:%03d", line.OfferID, index))
		row.SellerDiscount += int64(seller)
		row.MarketplaceDiscount += int64(platform)
		row.CustomerPaidForItem -= int64(platform + seller)
		units[index] = max(0, int64(unit-seller))
	}
	for _, refund := range refunds {
		for _, unitIndex := range refund.UnitIndices {
			if unitIndex >= 0 && unitIndex < len(units) {
				row.Returns += units[unitIndex]
				units[unitIndex] = 0
			}
		}
	}
	row.Entitlement = max(0, row.Gross-row.SellerDiscount-row.Returns)
	return true
}

func (index financeOrderIndex) purchaseForOrder(order orders.Order) commerce.Purchase {
	if purchase, ok := index.purchases[order.CheckoutID]; ok {
		return purchase
	}
	return index.purchases[order.PurchaseID]
}

func buildFinanceOrderBalance(state Workspace, index financeOrderIndex, order orders.Order, item orders.Item, asOf time.Time) FinanceOrderBalance {
	purchase := index.purchaseForOrder(order)
	row := FinanceOrderBalance{purchaseID: purchase.ID, ConfirmedAt: purchase.ConfirmedAt, ID: item.ID, OrderID: order.ID, OrderNumber: order.PurchaseNumber,
		ItemID: item.ID, ItemName: item.Name, StoreID: order.StoreID, StoreName: firstFinanceName(order.StoreDisplayName, index.names[order.StoreID]),
		PlacedAt: purchase.CreatedAt, Status: "awaiting_payment"}
	if purchase.ID == "" && (order.Payment == "success" || order.Payment == "paid" || order.Payment == "paid-credit") {
		row.Status = "missing_snapshot"
		return row
	}
	if purchase.ConfirmedAt == nil || !purchase.ConfirmedAt.Before(asOf) {
		return row
	}
	quote := index.quotes[purchase.QuoteID]
	line, ok := financeOrderQuoteLine(quote, order, item)
	if !ok || line.Markup != nil && line.CashUnitPrice == nil {
		row.Status = "missing_snapshot"
		return row
	}
	if !financeOrderItemAmounts(&row, quote, line, index.refunds[item.ID]) {
		row.Status = "missing_snapshot"
		return row
	}
	row.Commission = index.commissions[item.ID]
	payment := index.paid[item.ID]
	row.Paid, row.Offset = payment.ExternalAmount, payment.OffsetAmount
	row.Remaining = max(0, row.Entitlement-row.Paid-row.Offset)
	row.Overpaid = max(0, row.Paid+row.Offset-row.Entitlement-index.recovered[item.ID])
	row.RecoveryAvailable = max(0, row.Paid+row.Offset-row.Entitlement-index.recoveryReserved[item.ID])
	row.Reserved = max(0, index.reserved[item.ID]-row.Paid-row.Offset)
	row.Available = max(0, row.Remaining-row.Reserved)
	if row.Overpaid > 0 {
		row.Status = "overpaid"
		return row
	}
	if row.Remaining == 0 {
		row.Status = finance.SettlementSettled
		return row
	}
	policy := financeSellerPolicy(state.FinanceSellerPolicies, order.StoreID, purchase.CreatedAt)
	if policy == nil {
		row.Status = "missing_policy"
		return row
	}
	row.PolicyVersion = policy.Version
	anchor := *purchase.ConfirmedAt
	if policy.Anchor == "delivered" {
		if order.DeliveredAt == nil || !order.DeliveredAt.Before(asOf) {
			row.Status = "awaiting_delivery"
			return row
		}
		anchor = *order.DeliveredAt
	}
	if policy.RequireGatewayReceipt && quote.PaymentMethod.Kind == gatewayMethodKind && gatewayFunds(&quote) > 0 {
		matched := false
		for _, attempt := range index.attempts[purchase.ID] {
			if attempt.QuoteID != quote.ID || attempt.Status != "paid" {
				continue
			}
			receipt := index.receivables[attempt.ID]
			if receipt.ID == "" || receipt.Status != finance.ReceivableEstimated || index.reconciled[receipt.ID] < receipt.NetAmount {
				row.Status = "awaiting_gateway_receipt"
				return row
			}
			matched = true
			if day := index.receiptDates[receipt.ID]; day.After(anchor) {
				anchor = day
			}
		}
		if !matched {
			row.Status = "awaiting_gateway_receipt"
			return row
		}
	}
	due, err := sellerPolicyDue(*policy, anchor)
	if err != nil {
		row.Status = "invalid_policy"
		return row
	}
	row.DueAt = due
	row.Status = "scheduled"
	if due != nil && due.Before(asOf) {
		row.Status = "overdue"
	}
	return row
}

func recheckManagedSettlement(state Workspace, document finance.SettlementDocument, allocations []finance.PaymentAllocation, now time.Time) error {
	index := newFinanceOrderIndex(state, now.Add(time.Nanosecond))
	balances := map[string]FinanceOrderBalance{}
	for _, order := range state.Orders {
		if order.StoreID != document.PartyID || order.Status == "superseded" {
			continue
		}
		for _, item := range order.Items {
			balances[item.ID] = buildFinanceOrderBalance(state, index, order, item, now.Add(time.Nanosecond))
		}
	}
	paying := map[string]int64{}
	for _, allocation := range allocations {
		paying[allocation.LineID] = allocation.ExternalAmount + allocation.OffsetAmount
	}
	for _, line := range document.Lines {
		want := line.Amount
		if allocations != nil {
			want = paying[line.ID]
		}
		if want == 0 {
			continue
		}
		row, ok := balances[line.SourceID]
		if !ok || document.Kind == finance.SettlementKindSellerPayout && want > row.Remaining ||
			document.Kind == finance.SettlementKindSellerRecovery && want > row.Overpaid {
			return ErrConflict
		}
	}
	return nil
}
