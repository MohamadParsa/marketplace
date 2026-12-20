package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestFinanceDraftCorrectionsRetainHistoryWithoutPosting(t *testing.T) {
	service, repo := testService()
	ctx := context.Background()
	operator := actor(identity.RoleFinance)
	account, err := service.CreateFinanceAccount(ctx, operator, backoffice.FinanceAccountInput{Name: "حساب آزمون", Kind: finance.AccountCash, Currency: "IRR"})
	if err != nil {
		t.Fatal(err)
	}
	input := backoffice.FinanceBookEntryInput{EntryType: "پیش‌نویس", Amount: 1000, Currency: "IRR", ToAccountID: account.ID, IdempotencyKey: "editable-draft"}
	draft, err := service.CreateFinanceBookEntry(ctx, operator, input)
	if err != nil {
		t.Fatal(err)
	}
	input.Amount, input.EffectiveAt = 2000, draft.EffectiveAt
	draft, err = service.EditFinanceBookDraft(ctx, operator, draft.ID, backoffice.FinanceBookDraftChange{FinanceBookEntryInput: input, Version: draft.Version})
	if err != nil || draft.Amount != 2000 || draft.Version != 2 {
		t.Fatalf("edited draft: %+v %v", draft, err)
	}
	if _, err := service.CancelFinanceBookDraft(ctx, operator, draft.ID, backoffice.FinanceDraftCancel{Version: 1, Reason: "نسخهٔ قدیمی"}); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("stale cancellation: %v", err)
	}
	draft, err = service.CancelFinanceBookDraft(ctx, operator, draft.ID, backoffice.FinanceDraftCancel{Version: draft.Version, Reason: "پیش‌نویس اشتباه"})
	if err != nil || draft.Status != finance.BookCancelled {
		t.Fatalf("cancelled draft: %+v %v", draft, err)
	}
	if _, err := service.PostFinanceBookEntry(ctx, operator, backoffice.FinanceBookMutationInput{ID: draft.ID, Version: draft.Version, IdempotencyKey: "no-post"}); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("cancelled draft posted: %v", err)
	}
	account, err = service.EditFinanceAccount(ctx, operator, account.ID, backoffice.FinanceAccountChange{Version: account.Version, Name: "حساب بسته", Active: false})
	if err != nil || account.Active {
		t.Fatalf("account was not closed: %+v %v", account, err)
	}
	input.IdempotencyKey = "closed-account"
	if _, err := service.CreateFinanceBookEntry(ctx, operator, input); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("closed account accepted a new draft: %v", err)
	}
	view, err := service.ReadFinanceBook(ctx, operator)
	state, stateErr := repo.Snapshot(ctx)
	if err != nil || stateErr != nil || len(view.Entries) != 1 || len(view.Postings) != 0 || len(state.Audit) < 3 {
		t.Fatal("missing audit or invalid posting")
	}
}

func TestFinanceSettlementCancellationReleasesDraftAllocation(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	operator := actor(identity.RoleFinance)
	input := backoffice.FinanceSettlementInput{Kind: finance.SettlementKindSellerPayout, PartyID: "s2", Currency: "IRR",
		IdempotencyKey: "to-cancel", Lines: []backoffice.FinanceSettlementLineInput{{SourceType: finance.SettlementSourceSellerItem, SourceID: "i2", SourceAmount: 1000, Amount: 900}}}
	doc, err := service.CreateFinanceSettlement(ctx, operator, input)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = service.EditFinanceSettlementDraft(ctx, operator, doc.ID, backoffice.FinanceSettlementDraftChange{Version: doc.Version, Amounts: map[string]int64{doc.Lines[0].ID: 800}})
	if err != nil || doc.TotalAmount != 800 {
		t.Fatalf("edited draft: %+v %v", doc, err)
	}
	doc, err = service.CancelFinanceSettlementDraft(ctx, operator, doc.ID, backoffice.FinanceDraftCancel{Version: doc.Version, Reason: "سند آزمایشی"})
	if err != nil || doc.Status != finance.SettlementCancelled || doc.CancelledAt == nil {
		t.Fatalf("cancelled draft: %+v %v", doc, err)
	}
	input.IdempotencyKey = "replacement"
	if _, err := service.CreateFinanceSettlement(ctx, operator, input); err != nil {
		t.Fatalf("old draft still reserves amount: %v", err)
	}
}
