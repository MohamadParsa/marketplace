package backoffice_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestFinanceStatementPreviewImportAndDeduplication(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	actor := actor(identity.RoleFinance)
	account, err := service.CreateFinanceAccount(ctx, actor, backoffice.FinanceAccountInput{Name: "بانک صورت‌حساب آزمون", Kind: finance.AccountBank, Currency: "IRR"})
	if err != nil {
		t.Fatal(err)
	}
	input := backoffice.FinanceStatementInput{
		SourceType: finance.StatementBank, AccountID: account.ID, FileName: "bank-test.csv", FileHash: "hash-bank-test", Currency: "IRR",
		Rows: []backoffice.FinanceStatementRowInput{
			{ExternalID: "line-1", EffectiveAt: time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC), Amount: 250000, Currency: "IRR", Reference: "BANK-REF-1", Direction: finance.DirectionIn},
			{ExternalID: "line-2", EffectiveAt: time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC), Amount: 0, Currency: "IRR", Reference: "BANK-REF-2", Direction: finance.DirectionIn},
		},
	}
	preview, err := service.PreviewFinanceStatement(ctx, actor, input)
	if err != nil || len(preview.Rows) != 2 || preview.Rows[0].Status != "valid" || preview.Rows[1].Status != finance.StatementInvalid {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	imported, err := service.ImportFinanceStatement(ctx, actor, input)
	if err != nil || imported.Batch.Status != finance.StatementImported || imported.Batch.ImportedCount != 1 || imported.Batch.InvalidCount != 1 {
		t.Fatalf("import: %+v %v", imported, err)
	}
	repeated, err := service.ImportFinanceStatement(ctx, actor, input)
	if err != nil || repeated.Batch.ID != imported.Batch.ID {
		t.Fatalf("file retry: %+v %v", repeated, err)
	}
	input.FileHash = "hash-bank-test-2"
	input.Rows = append(input.Rows, input.Rows[0])
	preview, err = service.PreviewFinanceStatement(ctx, actor, input)
	if err != nil || preview.Rows[2].Status != finance.StatementDuplicate {
		t.Fatalf("duplicate row preview: %+v %v", preview, err)
	}
	snapshot, _ := repository.Snapshot(ctx)
	if len(snapshot.FinanceStatementBatches) != 1 || len(snapshot.FinanceStatementRows) != 2 || len(snapshot.FinanceBookEntries) != 0 {
		t.Fatalf("statement import changed wrong state: batches=%d rows=%d entries=%d", len(snapshot.FinanceStatementBatches), len(snapshot.FinanceStatementRows), len(snapshot.FinanceBookEntries))
	}
}
