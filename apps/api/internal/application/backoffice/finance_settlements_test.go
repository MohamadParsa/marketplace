package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestFinanceSettlementDraftApprovalPartialAndOffsetPayment(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	actor := actor(identity.RoleFinance)
	document, err := service.CreateFinanceSettlement(ctx, actor, backoffice.FinanceSettlementInput{
		Kind: finance.SettlementKindSellerPayout, PartyID: "s2", Currency: "IRR", IdempotencyKey: "settlement-draft-1",
		Lines: []backoffice.FinanceSettlementLineInput{{SourceType: finance.SettlementSourceSellerItem, SourceID: "i2", SourceAmount: 1000000, Amount: 600000}},
	})
	if err != nil || document.Status != finance.SettlementDraft || document.RemainingAmount != 600000 {
		t.Fatalf("draft: %+v %v", document, err)
	}
	document, err = service.ApproveFinanceSettlement(ctx, actor, backoffice.FinanceSettlementApprovalInput{ID: document.ID, Version: document.Version, IdempotencyKey: "settlement-approve-1"})
	if err != nil || document.Status != finance.SettlementApproved {
		t.Fatalf("approval: %+v %v", document, err)
	}
	payment, document, err := service.RecordFinanceSettlementPayment(ctx, actor, backoffice.FinanceSettlementPaymentInput{SettlementID: document.ID, Version: document.Version, Mode: finance.SettlementPaymentExternal, ExternalAmount: 400000, ExternalReference: "BANK-TEST-SETTLEMENT-1", IdempotencyKey: "settlement-payment-1"})
	if err != nil || payment.ExternalAmount != 400000 || document.Status != finance.SettlementPartial || document.RemainingAmount != 200000 {
		t.Fatalf("partial payment: %+v %+v %v", payment, document, err)
	}
	secondVersion := document.Version
	second, document, err := service.RecordFinanceSettlementPayment(ctx, actor, backoffice.FinanceSettlementPaymentInput{SettlementID: document.ID, Version: secondVersion, Mode: finance.SettlementPaymentOffset, OffsetAmount: 200000, OffsetApproved: true, PolicyReference: "POLICY-TEST-1", IdempotencyKey: "settlement-payment-2"})
	if err != nil || second.OffsetAmount != 200000 || document.Status != finance.SettlementSettled || document.RemainingAmount != 0 || document.ExternalPaid != 400000 || document.OffsetPaid != 200000 {
		t.Fatalf("offset completion: %+v %+v %v", second, document, err)
	}
	retry, retriedDocument, err := service.RecordFinanceSettlementPayment(ctx, actor, backoffice.FinanceSettlementPaymentInput{SettlementID: document.ID, Version: secondVersion, Mode: finance.SettlementPaymentOffset, OffsetAmount: 200000, OffsetApproved: true, PolicyReference: "POLICY-TEST-1", IdempotencyKey: "settlement-payment-2"})
	if err != nil || retry.ID != second.ID || retriedDocument.PaidAmount != document.PaidAmount {
		t.Fatalf("payment retry duplicated: %+v %+v %v", retry, retriedDocument, err)
	}
}

func TestFinanceSettlementRejectsInternalCommissionPendingPolicy(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.FinanceInternalCommissionCalculations = append(state.FinanceInternalCommissionCalculations, finance.InternalCommissionCalculation{
			ID: "internal-pending-1", Status: finance.InternalCommissionCalculated, DebtStatus: finance.InternalCommissionDebtPending, Currency: "IRR", CommissionAmount: 50000,
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, err := service.CreateFinanceSettlement(ctx, actor(identity.RoleFinance), backoffice.FinanceSettlementInput{
		Kind: finance.SettlementKindInternalCommission, PartyID: "person-1", Currency: "IRR", IdempotencyKey: "settlement-internal-pending-1",
		Lines: []backoffice.FinanceSettlementLineInput{{SourceType: finance.SettlementSourceInternalCommission, SourceID: "internal-pending-1", SourceAmount: 50000, Amount: 50000}},
	})
	if !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("pending internal commission was settled: %v", err)
	}
}
