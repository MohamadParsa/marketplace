package backoffice_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestInternalCommissionSnapshotsAssignmentAndRate(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.FinanceCommissionCalculations = append(state.FinanceCommissionCalculations, finance.CommissionCalculation{
			ID: "seller-commission-1", EventID: "order-event-1", Source: "cherriva", SourceVersion: 1,
			OrderID: "order-1", PurchaseID: "purchase-1", ItemID: "item-1", StoreID: "store-1", CategoryID: "category-1",
			Currency: "IRR", SaleUnitAmount: 1000000, Quantity: 2, BaseAmount: 2000000, CommissionAmount: 60000,
			Status: finance.CommissionAccepted, OccurredAt: now,
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	validTo := now.Add(24 * time.Hour)
	rate, err := service.CreateInternalCommissionRate(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionRateInput{StoreID: "store-1", CategoryID: "category-1", Role: finance.InternalCommissionRoleOperator, RateBPS: 500, ValidFrom: now.Add(-time.Hour), ValidTo: &validTo, IdempotencyKey: "internal-rate-1"})
	if err != nil {
		t.Fatal(err)
	}
	assignment, err := service.CreateInternalCommissionAssignment(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionAssignmentInput{PersonID: "person-1", StoreID: "store-1", CategoryID: "category-1", Role: finance.InternalCommissionRoleOperator, ValidFrom: now.Add(-time.Hour), ValidTo: &validTo, IdempotencyKey: "internal-assignment-1"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.CalculateInternalCommission(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionCalculationInput{SchemaVersion: 1, EventID: "internal-event-1", Source: "cherriva", SourceVersion: 1, CommissionCalculationID: "seller-commission-1", Role: finance.InternalCommissionRoleOperator, OccurredAt: now})
	if err != nil {
		t.Fatal(err)
	}
	calculation := result.Calculation
	if calculation.Status != finance.InternalCommissionCalculated || calculation.CommissionAmount != 100000 || calculation.BaseAmount != 2000000 || calculation.PersonID != "person-1" || calculation.AssignmentID != assignment.ID || calculation.AssignmentVersion != assignment.Version || calculation.RateID != rate.ID || calculation.RateVersion != rate.Version || calculation.DebtStatus != finance.InternalCommissionDebtPending {
		t.Fatalf("wrong internal commission snapshot: %+v", calculation)
	}
	replay, err := service.CalculateInternalCommission(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionCalculationInput{SchemaVersion: 1, EventID: "internal-event-1", Source: "cherriva", SourceVersion: 1, CommissionCalculationID: "seller-commission-1", Role: finance.InternalCommissionRoleOperator, OccurredAt: now})
	if err != nil || !replay.Replayed || replay.Calculation.CommissionAmount != 100000 {
		t.Fatalf("retry changed internal commission: %+v %v", replay, err)
	}
	if _, err = service.CreateInternalCommissionRate(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionRateInput{StoreID: "store-1", CategoryID: "category-1", Role: finance.InternalCommissionRoleOperator, RateBPS: 700, ValidFrom: now.Add(24 * time.Hour), IdempotencyKey: "internal-rate-2"}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.CreateInternalCommissionAssignment(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionAssignmentInput{PersonID: "person-1", StoreID: "store-1", CategoryID: "category-1", Role: finance.InternalCommissionRoleOperator, ValidFrom: now.Add(24 * time.Hour), IdempotencyKey: "internal-assignment-2"}); err != nil {
		t.Fatal(err)
	}
	view, err := service.ReadFinanceInternalCommissions(ctx, actor(identity.RoleFinance))
	if err != nil || len(view.Calculations) != 1 || view.Calculations[0].RateBPS != 500 || view.Calculations[0].PersonID != "person-1" {
		t.Fatalf("historical internal calculation changed: %+v %v", view, err)
	}
}

func TestInternalCommissionPolicyExceptionAndSeparateAdjustment(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.FinanceCommissionCalculations = append(state.FinanceCommissionCalculations, finance.CommissionCalculation{ID: "seller-commission-2", EventID: "order-event-2", Source: "cherriva", SourceVersion: 1, OrderID: "order-2", ItemID: "item-2", StoreID: "store-2", CategoryID: "category-2", Currency: "IRR", SaleUnitAmount: 500000, Quantity: 1, BaseAmount: 500000, Status: finance.CommissionAccepted, OccurredAt: now})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateInternalCommissionRate(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionRateInput{StoreID: "store-2", CategoryID: "category-2", Role: finance.InternalCommissionRoleRepresentative, RateBPS: 400, ValidFrom: now.Add(-time.Hour), IdempotencyKey: "internal-rate-3"}); err != nil {
		t.Fatal(err)
	}
	keys := []string{"internal-assignment-3", "internal-assignment-4"}
	for i, person := range []string{"person-2", "person-3"} {
		if _, err := service.CreateInternalCommissionAssignment(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionAssignmentInput{PersonID: person, StoreID: "store-2", CategoryID: "category-2", Role: finance.InternalCommissionRoleRepresentative, ValidFrom: now.Add(-time.Hour), IdempotencyKey: keys[i]}); err != nil {
			t.Fatal(err)
		}
	}
	result, err := service.CalculateInternalCommission(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionCalculationInput{SchemaVersion: 1, EventID: "internal-event-2", Source: "cherriva", SourceVersion: 1, CommissionCalculationID: "seller-commission-2", Role: finance.InternalCommissionRoleRepresentative, OccurredAt: now})
	if err != nil || result.Calculation.Status != finance.InternalCommissionException || result.Calculation.ExceptionCode != "multiple_assignments_policy_pending" {
		t.Fatalf("policy ambiguity was not exceptional: %+v %v", result, err)
	}
	adjustment, err := service.RecordInternalCommissionAdjustment(ctx, actor(identity.RoleFinance), backoffice.FinanceInternalCommissionAdjustmentInput{CalculationID: result.Calculation.ID, OrderID: result.Calculation.OrderID, ItemID: result.Calculation.ItemID, Role: result.Calculation.Role, Kind: finance.InternalCommissionAdjustmentReturn, Amount: -100000, Quantity: 1, Currency: "IRR", Reason: "مرجوعی آزمون", IdempotencyKey: "internal-adjustment-1"})
	if err != nil || adjustment.CalculationID != result.Calculation.ID {
		t.Fatalf("internal adjustment: %+v %v", adjustment, err)
	}
}
