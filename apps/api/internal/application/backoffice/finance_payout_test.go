package backoffice_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

func TestFinanceManualPayoutIsAtomicIdempotentAndScoped(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	admin := actor(identity.RoleFinance)
	seller := identity.User{ID: "seller-test", Surface: identity.SurfaceSeller, Active: true}
	placed := time.Now().Add(-72 * time.Hour)
	paid := placed.Add(time.Hour)
	err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.Orders = append(state.Orders, orders.Order{ID: "payout-order", StoreID: "s1", CheckoutID: "payout-purchase",
			Items: []orders.Item{{ID: "payout-item", Name: "Item", ProductID: "p1", OfferID: "payout-offer", Quantity: 1, UnitPrice: 10000000}}})
		if state.Commerce == nil {
			state.Commerce = &commerce.State{}
		}
		state.Commerce.Purchases = append(state.Commerce.Purchases, commerce.Purchase{ID: "payout-purchase", QuoteID: "payout-quote", CreatedAt: placed, ConfirmedAt: &paid})
		state.Commerce.Quotes = append(state.Commerce.Quotes, commerce.Quote{ID: "payout-quote",
			Lines: []commerce.LineSnapshot{{StoreID: "s1", ProductID: "p1", OfferID: "payout-offer", Quantity: 1, UnitPrice: 10000000}}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.SetFinanceSellerPolicy(ctx, admin, backoffice.FinanceSellerPolicyInput{StoreID: "s1", DayBasis: finance.DueCalendar, Anchor: "delivered", ValidFrom: placed.Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	before, err := service.ReadFinanceReport(ctx, admin, backoffice.FinanceReportQuery{StoreID: "s1", OrderID: "payout-order", SettlementOverview: true})
	if err != nil || len(before.OrderBalances) != 1 || before.StoreBalances[0].ClosingPayable != 10000000 ||
		before.OrderBalances[0].DueAt != nil || before.OrderBalances[0].Available != 10000000 {
		t.Fatalf("confirmed order without settlement date should remain payable: %+v %v", before, err)
	}
	var receipt bytes.Buffer
	if err := png.Encode(&receipt, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	input := backoffice.FinanceSettlementInput{
		Kind: finance.SettlementKindSellerPayout, PartyID: "s1", Currency: "IRR", IdempotencyKey: "manual-payout-test",
		Manual: &backoffice.FinanceManualPayout{Amount: 7000000, EffectiveAt: paid.Add(time.Hour), Receipt: receipt.Bytes()},
		Lines:  []backoffice.FinanceSettlementLineInput{{SourceType: finance.SettlementSourceSellerItem, SourceID: "payout-item", SourceAmount: 10000000, Amount: 7000000}},
	}
	if _, err := service.CreateFinanceSettlement(ctx, seller, input); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("seller write: %v", err)
	}
	input.Manual.Amount++
	if _, err := service.CreateFinanceSettlement(ctx, admin, input); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("mismatched allocation: %v", err)
	}
	input.Manual.Amount--
	doc, err := service.CreateFinanceSettlement(ctx, admin, input)
	if err != nil || doc.Status != finance.SettlementSettled || doc.PaidAmount != 7000000 {
		t.Fatalf("manual payout: %+v %v", doc, err)
	}
	same, err := service.CreateFinanceSettlement(ctx, admin, input)
	if err != nil || same.ID != doc.ID {
		t.Fatalf("retry: %+v %v", same, err)
	}
	input.IdempotencyKey = "another-payout"
	input.Manual.Amount, input.Lines[0].Amount = 1000000, 1000000
	if _, err := service.CreateFinanceSettlement(ctx, admin, input); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("duplicate receipt: %v", err)
	}
	view, err := service.ReadFinanceReport(ctx, seller, backoffice.FinanceReportQuery{StoreID: "s1", OrderID: "payout-order", SettlementOverview: true})
	if err != nil || len(view.OrderBalances) != 1 || view.OrderBalances[0].Remaining != 3000000 ||
		len(view.Trace) != 1 || !view.Trace[0].HasReceipt || len(view.Trace[0].Allocations) != 1 {
		t.Fatalf("payout trace and balance: %+v %v", view, err)
	}
	data, err := service.ReadFinancePayoutReceipt(ctx, seller, view.Trace[0].SourceID)
	if err != nil || len(data) == 0 {
		t.Fatalf("seller receipt: %v", err)
	}
	if _, err := service.ReadFinanceReport(ctx, seller, backoffice.FinanceReportQuery{StoreID: "s2", SettlementOverview: true}); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("seller other store report: %v", err)
	}
	err = repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.StoreMemberships = nil
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadFinancePayoutReceipt(ctx, seller, view.Trace[0].SourceID); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("seller without store cannot read receipt: %v", err)
	}
}
