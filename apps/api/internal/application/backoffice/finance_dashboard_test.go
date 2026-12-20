package backoffice

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

func TestFinanceDashboardUsesOrderSnapshotsAndRecordsDeductionsOnce(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, financeDashboardZone)
	to := from.AddDate(0, 0, 2)
	paid := from.Add(time.Hour)
	after := to.Add(time.Hour)
	cash := commerce.Amount(800)
	replacementCost := commerce.Amount(20)
	quote := commerce.Quote{
		ID: "quote", Total: 1975, ShippingTotal: 100, PackagingTotal: 25,
		PaymentMethod: commerce.PaymentMethod{Kind: gatewayMethodKind},
		Lines:         []commerce.LineSnapshot{{OfferID: "offer", ProductID: "product", StoreID: "seller", Quantity: 2, UnitPrice: 1000, CashUnitPrice: &cash}},
		Discount: &commerce.DiscountUsage{Allocations: []commerce.DiscountAllocation{
			{Key: "item:offer:000", Amount: 100, Platform: 60, Seller: 40},
			{Key: "shipping:seller", Amount: 50, Platform: 50},
		}},
	}
	state := Workspace{
		Commerce: &commerce.State{
			Quotes: []commerce.Quote{quote},
			Purchases: []commerce.Purchase{
				{ID: "purchase", QuoteID: quote.ID, ConfirmedAt: &paid},
				{ID: "unpaid", QuoteID: quote.ID},
				{ID: "outside", QuoteID: quote.ID, ConfirmedAt: &to},
				{ID: "replacement", ConfirmedAt: &paid, Replacement: &commerce.ReplacementOrder{SupplyCost: &replacementCost}},
			},
			OrderRefunds: []commerce.OrderRefund{
				{PurchaseID: "purchase", At: after, Amount: 900, Adjustments: []commerce.RefundAdjustment{{ItemID: "item", UnitIndices: []int{0}}}},
			},
			PaymentAttempts: []commerce.PaymentAttempt{
				{ID: "gateway-payment", PurchaseID: "purchase", QuoteID: quote.ID, Status: "paid", Amount: quote.Total,
					Gateway: &commerce.GatewayAttempt{Provider: "zibal", TrackingCode: "track", VerifiedAt: &paid}},
				{ID: "failed-retry", PurchaseID: "purchase", QuoteID: quote.ID, Status: "failed", Amount: quote.Total,
					Gateway: &commerce.GatewayAttempt{Provider: "zibal"}},
			},
		},
		Orders: []orders.Order{{ID: "order", CheckoutID: "purchase", StoreID: "seller",
			Items: []orders.Item{{ID: "item", OfferID: "offer", ProductID: "product", Quantity: 2, UnitPrice: 333}}}},
		FinanceCommissionCalculations: []finance.CommissionCalculation{
			{ID: "seller-commission", ItemID: "item", Currency: "IRR", Status: finance.CommissionAccepted, CommissionAmount: 80, OccurredAt: paid},
			{ID: "unrelated", ItemID: "different-item", Currency: "IRR", Status: finance.CommissionAccepted, CommissionAmount: 999, OccurredAt: paid},
		},
		FinanceCommissionAdjustments: []finance.CommissionAdjustment{
			{CalculationID: "seller-commission", Currency: "IRR", Amount: -40, CreatedAt: after},
		},
		FinanceInternalCommissionCalculations: []finance.InternalCommissionCalculation{
			{ID: "internal", ItemID: "item", Currency: "IRR", Status: finance.InternalCommissionCalculated, CommissionAmount: 25, OccurredAt: paid},
		},
		FinanceInternalCommissionAdjustments: []finance.InternalCommissionAdjustment{
			{CalculationID: "internal", Currency: "IRR", Amount: -5, CreatedAt: after},
		},
		FinanceReceivables: []finance.GatewayReceivable{
			{PaymentAttemptID: "gateway-payment", Currency: "IRR", Status: finance.ReceivableEstimated, GatewayFee: 99, FinancingFee: 12, OtherDeduction: 4, EffectiveAt: paid},
		},
		FinanceStatementRows: []finance.StatementRow{
			{ID: "actual", SourceType: finance.StatementProviderTransaction, Status: "valid", Direction: finance.DirectionIn, Currency: "IRR", GatewayID: "zibal", ExternalID: "track", Amount: int64(quote.Total), GatewayFee: 13, NetworkFee: 2, EffectiveAt: after},
			{ID: "cancelled", SourceType: finance.StatementProviderTransaction, Status: finance.StatementCancelled, Direction: finance.DirectionIn, Currency: "IRR", GatewayID: "zibal", ExternalID: "track", Amount: int64(quote.Total), GatewayFee: 777, EffectiveAt: after},
		},
		FinanceBookEntries: []finance.BookEntry{
			{ID: "expense", EntryType: finance.BookOperatingExpense, Status: finance.BookPosted, FromAccountID: "bank", Currency: "IRR", Amount: 18, EffectiveAt: paid},
			{ID: "reversal", ReversesEntryID: "expense", Status: finance.BookPosted, ToAccountID: "bank", Currency: "IRR", Amount: 18, EffectiveAt: paid},
			{ID: "shipping", EntryType: finance.BookFulfillmentExpense, Status: finance.BookPosted, FromAccountID: "bank", Currency: "IRR", Amount: 8, EffectiveAt: paid},
			{ID: "tax", EntryType: finance.BookTaxExpense, Status: finance.BookPosted, FromAccountID: "bank", Currency: "IRR", Amount: 7, EffectiveAt: paid},
			{ID: "other", EntryType: finance.BookOtherIncome, Status: finance.BookPosted, ToAccountID: "bank", Currency: "IRR", Amount: 10, EffectiveAt: paid},
			{ID: "draft", EntryType: finance.BookTaxExpense, Status: finance.BookDraft, FromAccountID: "bank", Currency: "IRR", Amount: 999, EffectiveAt: paid},
			{ID: "transfer", EntryType: "transfer", Status: finance.BookPosted, FromAccountID: "bank", ToAccountID: "cash", Currency: "IRR", Amount: 999, EffectiveAt: paid},
			{ID: "unknown", EntryType: "legacy", Status: finance.BookPosted, FromAccountID: "bank", Currency: "IRR", Amount: 999, EffectiveAt: paid},
		},
	}

	result := buildFinanceDashboard(state, after.Add(time.Minute), from, to)
	if result.Orders != 1 || result.Sales != 1975 || result.Refunds != 900 || result.NetSales != 1075 ||
		result.DeliveryCollections != 75 || result.MarketplaceDiscounts != 110 || result.SellerShare != 800 ||
		result.SellerCommission != 40 || result.SiteIncome != 250 || result.IncompleteOrders != 0 {
		t.Fatalf("incorrect sales and revenue: %+v", result)
	}
	if result.GatewayReportedFee != 15 || result.GatewayEstimatedFee != 0 || result.FinancingFee != 12 || result.GatewayOtherDeduction != 4 ||
		result.EstimatedGatewayPayments != 1 || result.UnpricedGatewayPayments != 0 || result.InternalCommission != 20 ||
		result.ReplacementCost != 20 || result.FulfillmentExpense != 8 || result.TaxExpense != 7 || result.OperatingExpense != 0 ||
		result.UnclassifiedBookEntries != 1 || result.Deductions != 86 || result.OperatingProfit != 164 {
		t.Fatalf("incorrect deductions or profit: %+v", result)
	}
	if len(result.Days) != 2 || result.Days[0].NetSales != 1075 || result.Days[1].Orders != 0 {
		t.Fatalf("wrong daily figures: %+v", result.Days)
	}

	state.FinanceStatementRows = nil
	result = buildFinanceDashboard(state, after.Add(time.Minute), from, to)
	if result.GatewayEstimatedFee != 99 || result.GatewayReportedFee != 0 || result.EstimatedGatewayPayments != 1 {
		t.Fatalf("missing statement should fall back to the contract estimate: %+v", result)
	}
	state.FinanceReceivables = nil
	state.Orders = nil
	result = buildFinanceDashboard(state, after.Add(time.Minute), from, to)
	if result.UnpricedGatewayPayments != 1 || result.IncompleteOrders != 1 {
		t.Fatalf("missing fees and seller snapshots should be visible: %+v", result)
	}
}

func TestFinanceDashboardRejectsNonAdminSurfacesAndRolesBeforeRead(t *testing.T) {
	var service Service
	for _, actor := range []identity.User{
		{Surface: identity.SurfaceSeller, Role: identity.RoleSuperAdmin},
		{Surface: identity.SurfaceFinance, Role: identity.RoleSuperAdmin},
		{Surface: identity.SurfaceBackoffice, Role: identity.RoleFinance, Permissions: []string{FinanceRead}},
		{Surface: identity.SurfaceBackoffice, Role: identity.RoleViewer},
	} {
		if _, err := service.ReadFinanceDashboard(context.Background(), actor, nil, nil); !errors.Is(err, ErrForbidden) {
			t.Fatalf("unexpected access for %s / %s: %v", actor.Surface, actor.Role, err)
		}
	}
}
