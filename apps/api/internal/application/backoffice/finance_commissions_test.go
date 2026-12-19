package backoffice_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

func TestCommissionSnapshotsPreMarkupAmountAndRateVersion(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.Products = append(state.Products, catalog.Product{ID: "commission-product", CategoryID: "commission-category"})
		state.Orders = append(state.Orders, orders.Order{ID: "commission-order", PurchaseID: "commission-purchase", StoreID: "s1", Items: []orders.Item{{ID: "commission-item", ProductID: "commission-product", OfferID: "commission-offer", Quantity: 2, UnitPrice: 1100000}}})
		state.Commerce = &commerce.State{
			Purchases: []commerce.Purchase{{ID: "commission-purchase", QuoteID: "commission-quote"}},
			Quotes:    []commerce.Quote{{ID: "commission-quote", Lines: []commerce.LineSnapshot{{OfferID: "commission-offer", ProductID: "commission-product", StoreID: "s1", UnitPrice: 1100000, CashUnitPrice: amountPtr(1000000), Quantity: 2}}}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	validUntil := now.Add(24 * time.Hour)
	rate, err := service.CreateCommissionRate(ctx, actor(identity.RoleFinance), backoffice.FinanceCommissionRateInput{CategoryID: "commission-category", RateBPS: 300, ValidFrom: now.Add(-time.Hour), ValidTo: &validUntil, IdempotencyKey: "commission-rate-1"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.CalculateCommission(ctx, actor(identity.RoleFinance), backoffice.FinanceCommissionCalculationInput{SchemaVersion: 1, EventID: "commission-event-1", Source: "cherriva", SourceVersion: 1, OrderID: "commission-order", ItemID: "commission-item", Currency: "IRR", SaleUnitAmount: 1000000, Quantity: 2, OccurredAt: now})
	if err != nil {
		t.Fatal(err)
	}
	calculation := result.Calculation
	if calculation.Status != finance.CommissionAccepted || calculation.BaseAmount != 2000000 || calculation.CommissionAmount != 60000 || calculation.RateID != rate.ID || calculation.RateVersion != rate.Version || calculation.RateBPS != 300 {
		t.Fatalf("wrong commission snapshot: %+v", calculation)
	}
	replay, err := service.CalculateCommission(ctx, actor(identity.RoleFinance), backoffice.FinanceCommissionCalculationInput{SchemaVersion: 1, EventID: "commission-event-1", Source: "cherriva", SourceVersion: 1, OrderID: "commission-order", ItemID: "commission-item", Currency: "IRR", SaleUnitAmount: 1000000, Quantity: 2, OccurredAt: now})
	if err != nil || !replay.Replayed || replay.Calculation.CommissionAmount != 60000 {
		t.Fatalf("retry changed calculation: %+v %v", replay, err)
	}
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.Commerce.Quotes[0].Lines[0].UnitPrice = 9000000
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	historical, err := service.ReadFinanceCommissions(ctx, actor(identity.RoleFinance))
	if err != nil || len(historical.Calculations) != 1 || historical.Calculations[0].CommissionAmount != 60000 {
		t.Fatalf("historical calculation changed after offer update: %+v %v", historical, err)
	}
	future := now.Add(48 * time.Hour)
	if _, err = service.CreateCommissionRate(ctx, actor(identity.RoleFinance), backoffice.FinanceCommissionRateInput{CategoryID: "commission-category", RateBPS: 500, ValidFrom: now.Add(24 * time.Hour), IdempotencyKey: "commission-rate-2"}); err != nil {
		t.Fatal(err)
	}
	if future.Before(now) {
		t.Fatal("invalid test clock")
	}
	historical, err = service.ReadFinanceCommissions(ctx, actor(identity.RoleFinance))
	if err != nil || historical.Calculations[0].RateBPS != 300 {
		t.Fatalf("historical rate changed: %+v %v", historical, err)
	}
}

func TestCommissionMissingRateIsExceptionAndAdjustmentIsSeparate(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.Products = append(state.Products, catalog.Product{ID: "commission-product-2", CategoryID: "unpriced-category"})
		state.Orders = append(state.Orders, orders.Order{ID: "commission-order-2", PurchaseID: "commission-purchase-2", StoreID: "s1", Items: []orders.Item{{ID: "commission-item-2", ProductID: "commission-product-2", OfferID: "commission-offer-2", Quantity: 2, UnitPrice: 1000000}}})
		state.Commerce = &commerce.State{Purchases: []commerce.Purchase{{ID: "commission-purchase-2"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	result, err := service.CalculateCommission(ctx, actor(identity.RoleFinance), backoffice.FinanceCommissionCalculationInput{SchemaVersion: 1, EventID: "commission-event-2", Source: "cherriva", SourceVersion: 1, OrderID: "commission-order-2", ItemID: "commission-item-2", Currency: "IRR", SaleUnitAmount: 1000000, Quantity: 2})
	if err != nil || result.Calculation.Status != finance.CommissionException || result.Calculation.ExceptionCode != "missing_commission_rate" || result.Calculation.CommissionAmount != 0 {
		t.Fatalf("missing rate was not exceptional: %+v %v", result, err)
	}
	adjustment, err := service.RecordCommissionAdjustment(ctx, actor(identity.RoleFinance), backoffice.FinanceCommissionAdjustmentInput{CalculationID: result.Calculation.ID, OrderID: result.Calculation.OrderID, ItemID: result.Calculation.ItemID, Kind: finance.CommissionAdjustmentReturn, Amount: -10000, Quantity: 1, Currency: "IRR", Reason: "مرجوعی آزمون", IdempotencyKey: "commission-adjustment-1"})
	if err != nil || adjustment.CalculationID != result.Calculation.ID {
		t.Fatalf("adjustment: %+v %v", adjustment, err)
	}
	view, err := service.ReadFinanceCommissions(ctx, actor(identity.RoleFinance))
	if err != nil || len(view.Calculations) != 1 || len(view.Adjustments) != 1 {
		t.Fatalf("adjustment mutated calculation collection: %+v %v", view, err)
	}
}

func amountPtr(value commerce.Amount) *commerce.Amount {
	return &value
}
