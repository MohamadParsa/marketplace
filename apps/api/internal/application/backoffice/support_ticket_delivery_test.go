package backoffice_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestSupportTicketSurvivesBaleFailureAndActivationDoesNotReplay(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	input := backoffice.CreateTicketInput{Subject: "پرسش اول", Body: "private-content"}
	raw, err := h.s.CreateTicket(ctx, h.buyer, input, "before-enable")
	old := decodeCommerce[backoffice.TicketMutationResult](t, raw, err)
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Integrations = &commerce.Integrations{Bale: commerce.BaleSettings{Enabled: true, ChatID: "-test", BackofficeURL: "https://panel.example.test", Events: []string{"support.ticket.created"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	input.Subject = "پرسش تازه"
	raw, err = h.s.CreateTicket(ctx, h.buyer, input, "after-enable")
	fresh := decodeCommerce[backoffice.TicketMutationResult](t, raw, err)
	sends := 0
	sender := messageSenderFunc(func(_ context.Context, m commerce.Message) backoffice.MessageResult {
		sends++
		if m.Recipient != "-test" || m.Channel != "bale" || !strings.Contains(m.Text, fresh.ID) ||
			strings.Contains(m.Text, old.ID) || strings.Contains(m.Text, input.Body) || strings.Contains(m.Text, input.Subject) {
			t.Fatal("wrong message payload")
		}
		return backoffice.MessageResult{Outcome: "permanent"}
	})
	if n, err := h.s.RunMessageWorkerOnce(ctx, sender); err != nil || n != 1 || sends != 1 {
		t.Fatal(n, sends, err)
	}
	if n, err := h.s.RunMessageWorkerOnce(ctx, sender); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	w, err := h.repo.Snapshot(ctx)
	if err != nil || len(w.Commerce.Messages) != 1 || w.Commerce.Messages[0].Status != "failed" {
		t.Fatal("Bale failure was not recorded")
	}
	for _, id := range []string{old.ID, fresh.ID} {
		d, err := h.s.ReadTicket(ctx, h.buyer, id, 0)
		if err != nil || len(d.Messages) != 1 || d.Messages[0].Body != input.Body {
			t.Fatal("ticket lost after delivery failure", err)
		}
	}
}
