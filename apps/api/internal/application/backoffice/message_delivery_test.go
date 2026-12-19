package backoffice_test

import (
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type messageSenderFunc func(context.Context, commerce.Message) backoffice.MessageResult

func (f messageSenderFunc) Deliver(c context.Context, m commerce.Message) backoffice.MessageResult {
	return f(c, m)
}
func TestMessageQueueAtomicProductionAndNoFundingNotification(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.add(t, h.buyer, "offer1", 1)
	p := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	h.approve(t, h.deposit(t, h.buyer, p.ID, "card-transfer", "150000", "MESSAGE-TEST"))
	w, _ := h.repo.Snapshot(ctx)
	var accepted int
	for _, message := range w.Commerce.Messages {
		if message.Event == "order.paid" {
			t.Fatal("funding created a paid message")
		}
		if message.Event == "order.accepted" && message.Channel == "sms" && message.RecipientUserID == h.buyer.ID {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("expected one customer registration SMS, got %d", accepted)
	}
	ps, _ := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	in := backoffice.PurchaseAdminInput{ID: p.ID, Version: ps[0].Version}
	key := h.key()
	if _, e := h.s.ConfirmPurchase(ctx, h.finance, in, key); e != nil {
		t.Fatal(e)
	}
	w, _ = h.repo.Snapshot(ctx)
	n := len(w.Commerce.Messages)
	if n == 0 {
		t.Fatal("no durable message")
	}
	h.s.ConfirmPurchase(ctx, h.finance, in, key)
	w, _ = h.repo.Snapshot(ctx)
	if len(w.Commerce.Messages) != n {
		t.Fatal("replay duplicated messages")
	}
	if _, e := h.s.ReadMessages(ctx, h.ops); e != backoffice.ErrForbidden {
		t.Fatal("nonadmin messages")
	}
	v, e := h.s.ReadMessages(ctx, h.admin)
	b, _ := json.Marshal(v)
	if e != nil || strings.Contains(string(b), "recipient") || strings.Contains(string(b), "text") {
		t.Fatal("private payload exposed")
	}
}
func TestMessageRetryScheduleAndUnknownLease(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Messages = []commerce.Message{{ID: "message", Status: "pending", CreatedAt: h.clock.Now(), DueAt: h.clock.Now(), Channel: "sms", Recipient: "09000000001", Text: "fixture"}}
		return nil
	})
	sender := messageSenderFunc(func(context.Context, commerce.Message) backoffice.MessageResult {
		return backoffice.MessageResult{Outcome: "temporary"}
	})
	for i, d := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 0} {
		if n, e := h.s.RunMessageWorkerOnce(ctx, sender); e != nil || n != 1 {
			t.Fatal(n, e)
		}
		w, _ := h.repo.Snapshot(ctx)
		m := w.Commerce.Messages[0]
		if m.Attempts != i+1 {
			t.Fatal("attempt count", m)
		}
		if i < 3 {
			if m.Status != "retry" || !m.DueAt.Equal(h.clock.Now().Add(d)) {
				t.Fatal("schedule", m)
			}
			if n, _ := h.s.RunMessageWorkerOnce(ctx, sender); n != 0 {
				t.Fatal("too early")
			}
			h.clock.now = h.clock.now.Add(d)
		} else if m.Status != "failed" {
			t.Fatal("max attempts")
		}
	}
	h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Messages[0].Status = "sending"
		w.Commerce.Messages[0].LeaseUntil = h.clock.Now().Add(-time.Second)
		return nil
	})
	if n, _ := h.s.RunMessageWorkerOnce(ctx, sender); n != 0 {
		t.Fatal("uncertain send replayed")
	}
	w, _ := h.repo.Snapshot(ctx)
	if w.Commerce.Messages[0].Status != "unknown" {
		t.Fatal("lost lease not tracked")
	}
}
func TestTwoMessageWorkersSendOnce(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Messages = []commerce.Message{{ID: "m", Status: "pending"}}
		return nil
	})
	var count atomic.Int32
	sender := messageSenderFunc(func(context.Context, commerce.Message) backoffice.MessageResult {
		count.Add(1)
		return backoffice.MessageResult{Outcome: "accepted", ProviderID: "fixture-1"}
	})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := h.s.RunMessageWorkerOnce(ctx, sender); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal("concurrent duplicate", count.Load())
	}
}
