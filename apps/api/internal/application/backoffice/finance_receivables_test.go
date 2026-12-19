package backoffice_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestGatewayReceivableUsesPaymentShareAndStableContract(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	actor := actor(identity.RoleFinance)
	now := time.Now().UTC().Add(-time.Hour)
	dueDays := 2
	_, err := service.CreateGatewayContract(ctx, actor, backoffice.GatewayContractInput{
		GatewayID: "lender", SubGatewayID: "plan-a", Name: "لندتک الف", Currency: "IRR",
		GatewayFeeBPS: 100, FinancingFeeBPS: 50, OtherDeductionBPS: 25,
		DueDays: &dueDays, DueDayBasis: finance.DueCalendar, ValidFrom: now, IdempotencyKey: "contract-a",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.IngestFinanceOperation(ctx, actor, backoffice.FinanceOperationInput{
		SchemaVersion: 1, EventID: "payment-a", EventType: finance.OperationPaymentSucceeded, Source: "cherriva", SourceVersion: 1,
		OrderID: "order-a", PurchaseID: "purchase-a", PaymentAttemptID: "attempt-a", GatewayID: "lender", SubGatewayID: "plan-a", Currency: "IRR", Amount: 100000,
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := service.ReadGatewayReceivables(ctx, actor)
	if err != nil || len(view) != 1 {
		t.Fatalf("receivables: %+v %v", view, err)
	}
	if view[0].Status != finance.ReceivableEstimated || view[0].GrossAmount != 100000 || view[0].GatewayFee != 1000 || view[0].FinancingFee != 500 || view[0].OtherDeduction != 250 || view[0].NetAmount != 98250 || view[0].ExpectedAt == nil {
		t.Fatalf("wrong receivable projection: %+v", view[0])
	}
	_, err = service.IngestFinanceOperation(ctx, actor, backoffice.FinanceOperationInput{
		SchemaVersion: 1, EventID: "payment-a", EventType: finance.OperationPaymentSucceeded, Source: "cherriva", SourceVersion: 1,
		OrderID: "order-a", PurchaseID: "purchase-a", PaymentAttemptID: "attempt-a", GatewayID: "lender", SubGatewayID: "plan-a", Currency: "IRR", Amount: 100000,
	})
	if err != nil {
		t.Fatal(err)
	}
	view, _ = service.ReadGatewayReceivables(ctx, actor)
	if len(view) != 1 {
		t.Fatalf("retry created duplicate receivable: %d", len(view))
	}
	_, err = service.CreateGatewayContract(ctx, actor, backoffice.GatewayContractInput{
		GatewayID: "lender", SubGatewayID: "plan-b", Name: "لندتک ب", Currency: "IRR", GatewayFeeBPS: 200, ValidFrom: now, IdempotencyKey: "contract-b",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.IngestFinanceOperation(ctx, actor, backoffice.FinanceOperationInput{
		SchemaVersion: 1, EventID: "payment-b", EventType: finance.OperationPaymentSucceeded, Source: "cherriva", SourceVersion: 1,
		OrderID: "order-b", PurchaseID: "purchase-b", PaymentAttemptID: "attempt-b", GatewayID: "lender", SubGatewayID: "plan-b", Currency: "IRR", Amount: 50000,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.IngestFinanceOperation(ctx, actor, backoffice.FinanceOperationInput{
		SchemaVersion: 1, EventID: "payment-mixed", EventType: finance.OperationPaymentSucceeded, Source: "cherriva", SourceVersion: 1,
		OrderID: "order-mixed", PurchaseID: "purchase-mixed", PaymentAttemptID: "attempt-mixed", GatewayID: "lender", SubGatewayID: "plan-a", Currency: "IRR", Amount: 30000,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.IngestFinanceOperation(ctx, actor, backoffice.FinanceOperationInput{
		SchemaVersion: 1, EventID: "payment-failed", EventType: finance.OperationPaymentFailed, Source: "cherriva", SourceVersion: 1,
		OrderID: "order-failed", PurchaseID: "purchase-failed", PaymentAttemptID: "attempt-failed", GatewayID: "lender", SubGatewayID: "plan-a", Currency: "IRR", Amount: 90000,
	})
	if err != nil {
		t.Fatal(err)
	}
	view, _ = service.ReadGatewayReceivables(ctx, actor)
	if len(view) != 3 {
		t.Fatalf("failed payment or mixed payment produced wrong count: %d", len(view))
	}
	for _, item := range view {
		if item.OperationID == "payment-mixed" && item.GrossAmount != 30000 {
			t.Fatalf("mixed payment used order total: %+v", item)
		}
		if item.OperationID == "payment-b" && item.GatewayFee != 1000 {
			t.Fatalf("second subgateway rate was not applied: %+v", item)
		}
	}

	_, err = service.IngestFinanceOperation(ctx, actor, backoffice.FinanceOperationInput{
		SchemaVersion: 1, EventID: "payment-missing-contract", EventType: finance.OperationPaymentSucceeded, Source: "cherriva", SourceVersion: 1,
		OrderID: "order-b", PurchaseID: "purchase-b", PaymentAttemptID: "attempt-b", GatewayID: "cash", Currency: "IRR", Amount: 50000,
	})
	if err != nil {
		t.Fatal(err)
	}
	view, _ = service.ReadGatewayReceivables(ctx, actor)
	var exception finance.GatewayReceivable
	for _, item := range view {
		if item.OperationID == "payment-missing-contract" {
			exception = item
		}
	}
	if exception.Status != finance.ReceivableException || exception.ExceptionCode != "missing_contract" {
		t.Fatalf("missing contract was not exceptional: %+v", exception)
	}
	_, err = service.CreateGatewayContract(ctx, actor, backoffice.GatewayContractInput{GatewayID: "cash", Name: "نقدی صفر", Currency: "IRR", ValidFrom: now, IdempotencyKey: "contract-cash-zero"})
	if err != nil {
		t.Fatal(err)
	}
	reprojected, err := service.ReprojectGatewayReceivable(ctx, actor, exception.ID)
	if err != nil || reprojected.Status != finance.ReceivableEstimated || reprojected.NetAmount != 50000 {
		t.Fatalf("reproject failed: %+v %v", reprojected, err)
	}
	snapshot, _ := repository.Snapshot(ctx)
	if len(snapshot.FinanceReceivables) != 4 {
		t.Fatalf("unexpected receivable count: %d", len(snapshot.FinanceReceivables))
	}
}
