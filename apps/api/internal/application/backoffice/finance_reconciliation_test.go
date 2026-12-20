package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestFinanceReconciliationSupportsPartialAndAggregateAllocation(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	actor := actor(identity.RoleFinance)
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.FinanceReceivables = []finance.GatewayReceivable{
			{ID: "recv-1", OperationID: "op-1", PaymentAttemptID: "attempt-1", GatewayID: "gw", Currency: "IRR", NetAmount: 1000, Status: finance.ReceivableEstimated},
			{ID: "recv-2", OperationID: "op-2", PaymentAttemptID: "attempt-2", GatewayID: "gw", Currency: "IRR", NetAmount: 500, Status: finance.ReceivableEstimated},
		}
		state.FinanceStatementBatches = []finance.StatementBatch{{ID: "batch-1", Status: finance.StatementImported}}
		state.FinanceStatementRows = []finance.StatementRow{{ID: "row-1", BatchID: "batch-1", Amount: 1500, Currency: "IRR", Reference: "attempt-1", Direction: finance.DirectionIn, Status: "valid"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	suggestions, err := service.SuggestFinanceMatches(ctx, actor)
	if err != nil || len(suggestions) == 0 {
		t.Fatalf("suggestions: %+v %v", suggestions, err)
	}
	first, err := service.AllocateFinanceMatch(ctx, actor, backoffice.FinanceAllocationInput{ReceivableID: "recv-1", StatementRowID: "row-1", Amount: 600, Reason: "تخصیص مرحله اول", IdempotencyKey: "alloc-1"})
	if err != nil || first.Amount != 600 {
		t.Fatalf("first allocation: %+v %v", first, err)
	}
	if _, err = service.AllocateFinanceMatch(ctx, actor, backoffice.FinanceAllocationInput{ReceivableID: "recv-1", StatementRowID: "row-1", Amount: 600, Reason: "تکرار با کلید جدید", IdempotencyKey: "alloc-over"}); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("over allocation returned %v", err)
	}
	if _, err = service.AllocateFinanceMatch(ctx, actor, backoffice.FinanceAllocationInput{ReceivableID: "recv-1", StatementRowID: "row-1", Amount: 600, Reason: "retry", IdempotencyKey: "alloc-1"}); err != nil {
		t.Fatalf("idempotent allocation: %v", err)
	}
	if _, err = service.AllocateFinanceMatch(ctx, actor, backoffice.FinanceAllocationInput{ReceivableID: "recv-1", StatementRowID: "row-1", Amount: 400, Reason: "تکمیل", IdempotencyKey: "alloc-2"}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.AllocateFinanceMatch(ctx, actor, backoffice.FinanceAllocationInput{ReceivableID: "recv-2", StatementRowID: "row-1", Amount: 500, Reason: "وصول تجمیعی", IdempotencyKey: "alloc-3"}); err != nil {
		t.Fatal(err)
	}
	view, err := service.ReadFinanceReconciliation(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, item := range view.Receivables {
		statuses[item.Receivable.ID] = item.Status
	}
	if statuses["recv-1"] != finance.ReconciliationMatched || statuses["recv-2"] != finance.ReconciliationMatched {
		t.Fatalf("receivable statuses: %+v", statuses)
	}
	if len(view.Statements) != 1 || view.Statements[0].Status != finance.ReconciliationMatched || view.Statements[0].Remaining != 0 {
		t.Fatalf("statement status: %+v", view.Statements)
	}
	if _, err := service.CancelFinanceStatementBatch(ctx, actor, "batch-1", "فایل اشتباه"); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("cancelled a matched file: %v", err)
	}
	if _, err := service.CancelFinanceMatch(ctx, actor, first.ID, "تطبیق اشتباه"); err != nil {
		t.Fatal(err)
	}
	view, err = service.ReadFinanceReconciliation(ctx, actor)
	if err != nil || len(view.Statements) != 1 || view.Statements[0].Remaining != 600 {
		t.Fatalf("cancelled allocation still constrains the statement: %+v %v", view.Statements, err)
	}
	report, err := service.ReadFinanceReport(ctx, actor, backoffice.FinanceReportQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var correction bool
	for _, row := range report.Trace {
		if row.RelatedSourceID == "recv-1" && row.Kind == "reconciliation" && row.Status == "cancelled" && row.Amount == -600 {
			correction = true
		}
	}
	if !correction {
		t.Fatal("cancellation was missing from the reconciliation report")
	}
}
