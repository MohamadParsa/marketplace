package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

func TestFinanceOperationReplayAndPendingReferences(t *testing.T) {
	service, repository := testService()
	input := backoffice.FinanceOperationInput{
		SchemaVersion: 1,
		EventID:       "evt-pending-1",
		EventType:     "order.placed",
		Source:        "cherriva",
		SourceVersion: 1,
		OrderID:       "missing-order",
		Currency:      "IRR",
		Amount:        120000,
		Quantity:      1,
	}
	first, err := service.IngestFinanceOperation(context.Background(), actor(identity.RoleFinance), input)
	if err != nil {
		t.Fatal(err)
	}
	if first.Operation.Status != "pending" || first.Operation.ExceptionCode == "" {
		t.Fatalf("missing reference was not queued: %+v", first.Operation)
	}
	replay, err := service.IngestFinanceOperation(context.Background(), actor(identity.RoleFinance), input)
	if err != nil || !replay.Replayed {
		t.Fatalf("same event was not replayed: %+v %v", replay, err)
	}
	if err = repository.Update(context.Background(), func(state *backoffice.Workspace) error {
		state.Orders = append(state.Orders, orders.Order{ID: "missing-order", PurchaseID: "BUY-501", StoreID: "s1"})
		state.Commerce.Purchases = append(state.Commerce.Purchases, commerce.Purchase{ID: "BUY-501", Status: "confirmed", Version: 1})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	input.Replay = true
	processed, err := service.IngestFinanceOperation(context.Background(), actor(identity.RoleFinance), input)
	if err != nil || processed.Operation.Status != "accepted" || !processed.Replayed {
		t.Fatalf("pending event was not reprocessed: %+v %v", processed, err)
	}
	input.Amount++
	if _, err = service.IngestFinanceOperation(context.Background(), actor(identity.RoleFinance), input); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("changed retry returned %v", err)
	}
	snapshot, _ := repository.Snapshot(context.Background())
	if len(snapshot.FinanceOperations) != 1 {
		t.Fatalf("duplicate operation stored: %d", len(snapshot.FinanceOperations))
	}
	readOnly := identity.User{ID: "finance-read", Role: "", Permissions: []string{backoffice.FinanceRead}, Active: true}
	if _, err = service.IngestFinanceOperation(context.Background(), readOnly, input); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("read-only role was allowed to ingest: %v", err)
	}
}

func TestFinanceOperationAcceptsKnownOperationalReferences(t *testing.T) {
	state := backofficememory.Fixture()
	state.Commerce = &commerce.State{
		Settings:        commerce.DefaultSettings(),
		Purchases:       []commerce.Purchase{{ID: "BUY-501", Status: "confirmed", Version: 1}},
		PaymentAttempts: []commerce.PaymentAttempt{{ID: "attempt-1", PurchaseID: "BUY-501", Status: "paid"}},
	}
	repository := backofficememory.New(state)
	service := backoffice.NewService(repository, authmemory.Clock{}, authmemory.Random{})
	result, err := service.IngestFinanceOperation(context.Background(), actor(identity.RoleFinance), backoffice.FinanceOperationInput{
		SchemaVersion:    1,
		EventID:          "evt-payment-1",
		EventType:        "payment.succeeded",
		Source:           "cherriva",
		SourceVersion:    2,
		OrderID:          "ORD-1043",
		PurchaseID:       "BUY-501",
		ItemID:           "i2",
		StoreID:          "s2",
		PaymentAttemptID: "attempt-1",
		PaymentSource:    "gateway:test",
		Currency:         "IRR",
		Amount:           8400000,
		Quantity:         2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Operation.Status != "accepted" || result.Operation.PurchaseID != "BUY-501" {
		t.Fatalf("known references were not accepted: %+v", result.Operation)
	}
}
