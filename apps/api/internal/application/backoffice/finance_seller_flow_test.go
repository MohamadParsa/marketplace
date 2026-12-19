package backoffice_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

func TestSellerFinanceOrderBalancesRebuildFromAllocatedPaymentsAndReturns(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	admin := actor(identity.RoleFinance)
	created := time.Now().UTC().Add(-48 * time.Hour)
	paid := created.Add(time.Hour)
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.Orders = append(state.Orders,
			orders.Order{ID: "test-seller-order-a", PurchaseID: "test-finance-purchase", StoreID: "s1", Items: []orders.Item{{ID: "line-a", Name: "Item A", ProductID: "p1", OfferID: "offer-a", Quantity: 1, UnitPrice: 5000000}}},
			orders.Order{ID: "test-seller-order-b", PurchaseID: "test-finance-purchase", StoreID: "s1", Items: []orders.Item{{ID: "line-b", Name: "Item B", ProductID: "p2", OfferID: "offer-b", Quantity: 1, UnitPrice: 4000000}}},
			orders.Order{ID: "test-seller-order-c", PurchaseID: "test-finance-purchase", StoreID: "s2", Items: []orders.Item{{ID: "line-c", Name: "Item C", ProductID: "p3", OfferID: "offer-c", Quantity: 1, UnitPrice: 6000000}}},
		)
		c := state.Commerce
		if c == nil {
			c = &commerce.State{}
			state.Commerce = c
		}
		c.Purchases = append(c.Purchases, commerce.Purchase{ID: "test-finance-purchase", QuoteID: "test-finance-quote", CreatedAt: created, ConfirmedAt: &paid})
		c.Quotes = append(c.Quotes, commerce.Quote{ID: "test-finance-quote", Lines: []commerce.LineSnapshot{
			{StoreID: "s1", ProductID: "p1", OfferID: "offer-a", Quantity: 1, UnitPrice: 5000000},
			{StoreID: "s1", ProductID: "p2", OfferID: "offer-b", Quantity: 1, UnitPrice: 4000000},
			{StoreID: "s2", ProductID: "p3", OfferID: "offer-c", Quantity: 1, UnitPrice: 6000000},
		}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, rule := range []struct {
		store string
		days  int
	}{{"s1", 2}, {"s2", 5}} {
		if _, err := service.SetFinanceSellerPolicy(ctx, admin, backoffice.FinanceSellerPolicyInput{StoreID: rule.store, Days: rule.days, DayBasis: finance.DueCalendar, Anchor: "paid", ValidFrom: created.Add(-time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	doc, err := service.CreateFinanceSettlement(ctx, admin, backoffice.FinanceSettlementInput{
		Kind: finance.SettlementKindSellerPayout, PartyID: "s1", Currency: "IRR", EnforceEligibility: true, IdempotencyKey: "allocation-doc",
		Lines: []backoffice.FinanceSettlementLineInput{
			{SourceType: finance.SettlementSourceSellerItem, SourceID: "line-a", SourceAmount: 5000000, Amount: 5000000},
			{SourceType: finance.SettlementSourceSellerItem, SourceID: "line-b", SourceAmount: 4000000, Amount: 4000000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = service.ApproveFinanceSettlement(ctx, admin, backoffice.FinanceSettlementApprovalInput{ID: doc.ID, Version: doc.Version, IdempotencyKey: "approve-allocation"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = service.RecordFinanceSettlementPayment(ctx, admin, backoffice.FinanceSettlementPaymentInput{
		SettlementID: doc.ID, Version: doc.Version, Mode: finance.SettlementPaymentExternal,
		ExternalAmount: 8000000, ExternalReference: "ALLOCATION-BANK-1", IdempotencyKey: "pay-allocation",
		Allocations: []finance.PaymentAllocation{{LineID: doc.Lines[0].ID, ExternalAmount: 5000000}, {LineID: doc.Lines[1].ID, ExternalAmount: 3000000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	seller := identity.User{ID: "seller-test", Surface: identity.SurfaceSeller, Active: true}
	view, err := service.ReadFinanceReport(ctx, seller, backoffice.FinanceReportQuery{OrderID: "test-seller-order-b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.OrderBalances) != 1 || view.OrderBalances[0].Paid != 3000000 || view.OrderBalances[0].Remaining != 1000000 || view.OrderBalances[0].DueAt == nil {
		t.Fatalf("order balance from its allocated share: %+v", view.OrderBalances)
	}
	found := false
	for _, row := range view.Trace {
		if row.Reference == "ALLOCATION-BANK-1" && len(row.Allocations) == 2 {
			found = true
		}
	}
	if !found {
		t.Fatal("reference must resolve to the order allocations")
	}
	other, err := service.ReadFinanceReport(ctx, seller, backoffice.FinanceReportQuery{OrderID: "test-seller-order-c"})
	if err != nil || len(other.OrderBalances) != 0 {
		t.Fatalf("unrelated store was exposed: %+v %v", other.OrderBalances, err)
	}
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.Commerce.OrderRefunds = append(state.Commerce.OrderRefunds, commerce.OrderRefund{ID: "test-return", PurchaseID: "test-finance-purchase", At: time.Now().Add(-time.Minute), Adjustments: []commerce.RefundAdjustment{{OrderID: "test-seller-order-b", ItemID: "line-b", StoreID: "s1", UnitIndices: []int{0}}}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	view, err = service.ReadFinanceReport(ctx, seller, backoffice.FinanceReportQuery{OrderID: "test-seller-order-b"})
	if err != nil || len(view.OrderBalances) != 1 || view.OrderBalances[0].Overpaid != 3000000 || view.OrderBalances[0].Paid != 3000000 {
		t.Fatalf("return must preserve payment and expose recoverable balance: %+v %v", view.OrderBalances, err)
	}
}
