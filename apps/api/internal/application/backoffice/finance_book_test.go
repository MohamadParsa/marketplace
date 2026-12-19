package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestFinanceBookDraftPostAndReverseKeepHistory(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	financeActor := actor(identity.RoleFinance)
	bank, err := service.CreateFinanceAccount(ctx, financeActor, backoffice.FinanceAccountInput{Name: "بانک آزمون", Kind: finance.AccountBank, Currency: "IRR", BankName: "بانک ساختگی", BankRef: "TEST-IBAN-1"})
	if err != nil {
		t.Fatal(err)
	}
	cash, err := service.CreateFinanceAccount(ctx, financeActor, backoffice.FinanceAccountInput{Name: "صندوق آزمون", Kind: finance.AccountCash, Currency: "IRR"})
	if err != nil {
		t.Fatal(err)
	}
	draft, err := service.CreateFinanceBookEntry(ctx, financeActor, backoffice.FinanceBookEntryInput{EntryType: "واریز آزمون", Amount: 500000, Currency: "IRR", FromAccountID: bank.ID, ToAccountID: cash.ID, BankReference: "BANK-TEST-1", Description: "ثبت ساختگی", IdempotencyKey: "book-draft-1"})
	if err != nil || draft.Status != finance.BookDraft {
		t.Fatalf("draft: %+v %v", draft, err)
	}
	view, err := service.ReadFinanceBook(ctx, financeActor)
	if err != nil || len(view.Postings) != 0 {
		t.Fatalf("draft changed postings: %+v %v", view, err)
	}
	posted, err := service.PostFinanceBookEntry(ctx, financeActor, backoffice.FinanceBookMutationInput{ID: draft.ID, Version: draft.Version, IdempotencyKey: "book-post-1"})
	if err != nil || posted.Status != finance.BookPosted {
		t.Fatalf("post: %+v %v", posted, err)
	}
	view, _ = service.ReadFinanceBook(ctx, financeActor)
	if len(view.Postings) != 2 || balance(view, bank.ID) != -500000 || balance(view, cash.ID) != 500000 {
		t.Fatalf("posted balances: %+v", view)
	}
	reversal, err := service.ReverseFinanceBookEntry(ctx, financeActor, backoffice.FinanceBookMutationInput{ID: posted.ID, Version: posted.Version, IdempotencyKey: "book-reverse-1", Reason: "اصلاح ثبت آزمون"})
	if err != nil || reversal.ReversesEntryID != posted.ID {
		t.Fatalf("reversal: %+v %v", reversal, err)
	}
	view, _ = service.ReadFinanceBook(ctx, financeActor)
	if len(view.Entries) != 2 || len(view.Postings) != 4 || balance(view, bank.ID) != 0 || balance(view, cash.ID) != 0 {
		t.Fatalf("reversal balances/history: %+v", view)
	}
	viewer := actor(identity.RoleViewer)
	if _, err = service.CreateFinanceAccount(ctx, viewer, backoffice.FinanceAccountInput{Name: "نباید ساخته شود", Kind: finance.AccountCash, Currency: "IRR"}); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("viewer account creation: %v", err)
	}
}

func balance(view backoffice.FinanceBookView, accountID string) int64 {
	for _, item := range view.Balances {
		if item.Account.ID == accountID {
			return item.Balance
		}
	}
	return 0
}
