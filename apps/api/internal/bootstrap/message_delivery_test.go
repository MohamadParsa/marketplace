package bootstrap_test

import (
	"context"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type acceptedMessageSender struct{ t *testing.T }

func (s acceptedMessageSender) Deliver(_ context.Context, m commerce.Message) backoffice.MessageResult {
	s.t.Helper()
	if m.ID != "durable-message" || m.SMS == nil || m.SMS.Delivery == nil || m.SMS.Delivery.TemplateID != 32 ||
		len(m.SMS.Delivery.Parameters) != 1 || m.SMS.Delivery.Parameters[0] != (commerce.SMSValue{Name: "ORDERID", Value: "1042"}) {
		s.t.Fatal("wrong message or configuration after restart", m)
	}
	return backoffice.MessageResult{Outcome: "accepted", ProviderID: "fixture-7"}
}

func TestMessageQueuePostgresSurvivesRestart(t *testing.T) {
	repo, pool := cachePostgres(t)
	ctx := context.Background()
	now := time.Now().UTC()
	storageSize := func() int64 {
		t.Helper()
		var size int64
		if err := pool.QueryRow(ctx, "SELECT pg_total_relation_size('review_workspace_storage')").Scan(&size); err != nil {
			t.Fatal(err)
		}
		return size
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		*w = commerceSeed()
		w.Commerce.Messages = []commerce.Message{
			{ID: "durable-message", Event: "order.accepted", Status: commerce.MessageAwaitingSMSTemplate, DueAt: now,
				Channel: commerce.OrderAlertSMS, Recipient: "09000000001", SMS: &commerce.OrderSMSMessage{
					TemplateKey: "order.accepted", Values: map[string]string{"order_number": "1042"},
				}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s := backoffice.NewService(repo, authmemory.Clock{}, authmemory.Random{})
	actor := identity.User{ID: "admin", Surface: identity.SurfaceBackoffice, Role: identity.RoleSuperAdmin}
	sizeBefore := storageSize()
	if n, err := s.RunMessageWorkerOnce(ctx, acceptedMessageSender{t}); n != 0 || err != nil || storageSize() != sizeBefore {
		t.Fatal("waiting for template should not send or grow storage", n, err)
	}
	if _, err := s.SaveOrderSMSTemplate(ctx, actor, backoffice.OrderSMSTemplateInput{
		Event: "customer.default", TemplateID: "32",
		Parameters: []commerce.OrderSMSParameter{{Name: "ORDERID", Field: "order_number"}},
	}, "template"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Messages = append(w.Commerce.Messages, commerce.Message{
			ID: "legacy", Status: "pending", DueAt: now, Channel: commerce.OrderAlertSMS, Text: "legacy text",
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := reviewpostgres.New(ctx, pool, backoffice.Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	s = backoffice.NewService(reopened, authmemory.Clock{}, authmemory.Random{})
	if n, err := s.RunMessageWorkerOnce(ctx, acceptedMessageSender{t}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	w, err := reopened.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sent, legacy := w.Commerce.Messages[0], w.Commerce.Messages[1]
	if sent.Status != "sent" || len(sent.History) != 1 || sent.History[0].ProviderID != "fixture-7" ||
		sent.SMS == nil || sent.SMS.Delivery != nil {
		t.Fatal("queue state lost")
	}
	if legacy.Status != "cancelled" || legacy.Text != "legacy text" || len(legacy.History) != 1 ||
		legacy.History[0].Outcome != "legacy-sms-format" {
		t.Fatal("legacy SMS must keep its history without being sent via Verify")
	}
	t.Logf("workspace storage: before template %d bytes; after delivery %d bytes", sizeBefore, storageSize())
}
