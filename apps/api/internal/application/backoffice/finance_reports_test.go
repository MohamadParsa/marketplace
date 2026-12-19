package backoffice_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestFinanceReportKeepsFinancialDomainsSeparateAndTraceable(t *testing.T) {
	service, repository := testService()
	ctx := context.Background()
	at := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	if err := repository.Update(ctx, func(state *backoffice.Workspace) error {
		state.FinanceOperations = append(state.FinanceOperations, finance.Operation{ID: "report-operation-1", EventID: "report-event-1", EventType: finance.OperationPaymentSucceeded, OrderID: "ORD-1043", PurchaseID: "BUY-501", ItemID: "i2", StoreID: "s2", GatewayID: "gateway-a", SubGatewayID: "plan-a", Currency: "IRR", Amount: 8400000, Status: finance.OperationAccepted, OccurredAt: at})
		state.FinanceReceivables = append(state.FinanceReceivables, finance.GatewayReceivable{ID: "report-receivable-1", OperationID: "report-operation-1", OrderID: "ORD-1043", PurchaseID: "BUY-501", GatewayID: "gateway-a", SubGatewayID: "plan-a", Currency: "IRR", GrossAmount: 8400000, NetAmount: 8300000, Status: finance.ReceivableEstimated, EffectiveAt: at})
		state.FinanceStatementRows = append(state.FinanceStatementRows, finance.StatementRow{ID: "report-statement-1", BatchID: "report-batch-1", GatewayID: "gateway-a", SubGatewayID: "plan-a", Currency: "IRR", Amount: 5000000, Status: "valid", EffectiveAt: at})
		state.FinanceBookEntries = append(state.FinanceBookEntries, finance.BookEntry{ID: "report-book-1", Currency: "IRR", Amount: 1200000, Status: finance.BookPosted, EffectiveAt: at})
		state.FinanceCommissionCalculations = append(state.FinanceCommissionCalculations, finance.CommissionCalculation{ID: "report-seller-commission-1", OrderID: "ORD-1043", PurchaseID: "BUY-501", ItemID: "i2", StoreID: "s2", CategoryID: "c2", Currency: "IRR", BaseAmount: 2000000, CommissionAmount: 60000, Status: finance.CommissionAccepted, OccurredAt: at})
		state.FinanceInternalCommissionCalculations = append(state.FinanceInternalCommissionCalculations, finance.InternalCommissionCalculation{ID: "report-internal-commission-1", OrderID: "ORD-1043", PurchaseID: "BUY-501", ItemID: "i2", StoreID: "s2", CategoryID: "c2", Currency: "IRR", BaseAmount: 2000000, CommissionAmount: 100000, Status: finance.InternalCommissionCalculated, DebtStatus: "approved", OccurredAt: at})
		state.FinanceSettlementDocuments = append(state.FinanceSettlementDocuments, finance.SettlementDocument{ID: "report-settlement-1", Kind: finance.SettlementKindSellerPayout, PartyID: "s2", Currency: "IRR", TotalAmount: 700000, PaidAmount: 300000, RemainingAmount: 400000, Status: finance.SettlementPartial, CreatedAt: at, Lines: []finance.SettlementLine{{SourceType: finance.SettlementSourceSellerItem, SourceID: "i2", SourceAmount: 700000, Amount: 700000, Currency: "IRR"}}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	view, err := service.ReadFinanceReport(ctx, actor(identity.RoleFinance), backoffice.FinanceReportQuery{GatewayID: "gateway-a", SubGatewayID: "plan-a", From: ptrTime(at.Add(-time.Hour)), To: ptrTime(at.Add(time.Hour))})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Trace) != 3 || len(view.Summary.Operations) != 1 || len(view.Summary.Receivables) != 1 || len(view.Summary.Statements) != 1 {
		t.Fatalf("gateway report was not filtered or separated: %+v", view)
	}
	if view.Summary.Operations[0].Amount != 8400000 || view.Summary.Receivables[0].Amount != 8300000 || view.Summary.Statements[0].Amount != 5000000 {
		t.Fatalf("financial domains were merged: %+v", view.Summary)
	}
	if len(view.Summary.Operations[0].TraceIDs) != 1 || view.Summary.Operations[0].TraceIDs[0] != "operation:report-operation-1" {
		t.Fatalf("summary is not traceable: %+v", view.Summary.Operations[0])
	}
	all, err := service.ReadFinanceReport(ctx, actor(identity.RoleFinance), backoffice.FinanceReportQuery{StoreID: "s2", CategoryID: "c2"})
	if err != nil || len(all.Summary.SellerCommissions) != 1 || len(all.Summary.InternalCommissions) != 1 || len(all.Summary.Settlements) != 1 {
		t.Fatalf("store/category report missing domains: %+v %v", all, err)
	}
}

func TestSellerFinanceReportCannotSeeAnotherStore(t *testing.T) {
	state := backofficememory.Fixture()
	state.FinanceOperations = append(state.FinanceOperations,
		finance.Operation{ID: "seller-report-s1", StoreID: "s1", Currency: "IRR", Amount: 100, Status: finance.OperationAccepted, OccurredAt: time.Now().UTC()},
		finance.Operation{ID: "seller-report-s2", StoreID: "s2", Currency: "IRR", Amount: 200, Status: finance.OperationAccepted, OccurredAt: time.Now().UTC()},
		finance.Operation{ID: "seller-unallocated-payment", StoreID: "s1", EventType: finance.OperationPaymentSucceeded, Currency: "IRR", Amount: 600, Status: finance.OperationAccepted},
	)
	state.FinanceInternalCommissionCalculations = []finance.InternalCommissionCalculation{{ID: "internal", StoreID: "s1"}}
	state.FinanceReceivables = []finance.GatewayReceivable{{ID: "unallocated-receivable", OperationID: "seller-unallocated-payment"}}
	state.FinanceSettlementDocuments = []finance.SettlementDocument{
		{ID: "internal-document", Kind: finance.SettlementKindInternalCommission, Lines: []finance.SettlementLine{{SourceID: "internal", SourceType: finance.SettlementSourceInternalCommission}}},
		{ID: "seller-document", Kind: finance.SettlementKindSellerPayout, PartyID: "s1"},
	}
	state.FinanceSettlementPayments = []finance.SettlementPayment{{ID: "internal-payment", SettlementID: "internal-document"}, {ID: "seller-payment", SettlementID: "seller-document"}}
	repository := backofficememory.New(state)
	service := backoffice.NewService(repository, authmemory.Clock{}, authmemory.Random{})
	seller := identity.User{ID: "seller-test", Surface: identity.SurfaceSeller, Active: true}
	view, err := service.ReadFinanceReport(context.Background(), seller, backoffice.FinanceReportQuery{})
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[string]bool{"seller-report-s1": true, "seller-document": true, "seller-payment": true}
	for _, row := range view.Trace {
		if row.StoreID != "s1" || !wanted[row.SourceID] {
			t.Fatalf("seller saw a private or unallocated record: %+v", row)
		}
		delete(wanted, row.SourceID)
	}
	if len(wanted) != 0 {
		t.Fatalf("seller did not see store records: %v", wanted)
	}
	if _, err = service.ReadFinanceReport(context.Background(), seller, backoffice.FinanceReportQuery{StoreID: "s2"}); err == nil {
		t.Fatal("seller was allowed to request another store")
	}
}

func ptrTime(value time.Time) *time.Time { return &value }
