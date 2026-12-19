package backoffice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestOrderSMSTemplateUsesPurchaseSnapshotsAndKeepsQueuedText(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	event := "order.accepted"
	initial, err := h.s.ReadOrderSMSTemplates(ctx, h.admin)
	if err != nil || len(initial.Templates) < 10 || len(initial.Placeholders) < 5 {
		t.Fatal("template defaults are not available", err)
	}
	for _, text := range []string{"{{api_key}}", "{{customer_name", "}}"} {
		if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, backoffice.OrderSMSTemplateInput{
			Event: event, Text: text,
		}, h.key()); !errors.Is(err, backoffice.ErrSMSTemplate) {
			t.Fatal("unexpected template validation result", err)
		}
	}
	in := backoffice.OrderSMSTemplateInput{
		Event: event, Text: "آزمایش {{order_number}} | {{customer_name}} | {{items}} | {{shipping_method}}",
	}
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.ops, in, h.key()); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("non-admin edited the template", err)
	}
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, in, h.key()); err != nil {
		t.Fatal(err)
	}
	h.add(t, h.buyer, "offer1", 1)
	p := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	w, err := h.repo.Snapshot(ctx)
	if err != nil || len(w.Commerce.Messages) != 1 {
		t.Fatal("registration SMS was not queued once", err)
	}
	original := w.Commerce.Messages[0]
	if original.Event != event || !strings.Contains(original.Text, p.Number) ||
		!strings.Contains(original.Text, "× 1") || strings.Contains(original.Text, "{{") || original.RecipientUserID != h.buyer.ID {
		t.Fatal("registration SMS did not resolve the template")
	}
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, backoffice.OrderSMSTemplateInput{Event: event, Version: 1}, h.key()); err != nil {
		t.Fatal("could not restore the default", err)
	}
	current, err := h.repo.Snapshot(ctx)
	if err != nil || current.Commerce.Messages[0].Text != original.Text {
		t.Fatal("editing an SMS template changed a queued SMS", err)
	}
}
