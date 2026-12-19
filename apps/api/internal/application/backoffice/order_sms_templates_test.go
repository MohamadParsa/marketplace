package backoffice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestOrderSMSRoutesRegistrationAndStatusesThroughApprovedTemplates(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.s.ConfigureSMS(backoffice.SMSRuntime{APIKey: "fixture", TemplateID: 31})
	initial, err := h.s.ReadOrderSMSTemplates(ctx, h.admin)
	if err != nil || len(initial.Templates) < 10 || initial.Templates[0].Event != "seller.order.accepted" {
		t.Fatal("template directory", err)
	}
	input := backoffice.OrderSMSTemplateInput{
		Event: "customer.default", TemplateID: "۳۲",
		Parameters: []commerce.OrderSMSParameter{{Name: "ORDERID", Field: "order_number"}, {Name: "STATUS", Field: "status"}},
	}
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.ops, input, h.key()); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("non-admin edited the template", err)
	}
	for _, invalid := range []backoffice.OrderSMSTemplateInput{
		{Event: "customer.default", TemplateID: "31", Parameters: input.Parameters},
		{Event: "customer.default", TemplateID: "32", Parameters: []commerce.OrderSMSParameter{{Name: "KEY", Field: "api_key"}}},
		{Event: "seller.order.accepted", TemplateID: "32", Parameters: []commerce.OrderSMSParameter{{Name: "PERSON", Field: "customer_name"}}},
		{Event: "customer.default", TemplateID: "32", Parameters: []commerce.OrderSMSParameter{{Name: "DUP", Field: "order_number"}, {Name: "dup", Field: "status"}}},
	} {
		if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, invalid, h.key()); !errors.Is(err, backoffice.ErrSMSTemplate) {
			t.Fatal("unexpected template validation result", err)
		}
	}
	h.add(t, h.buyer, "offer1", 1)
	p := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	w, err := h.repo.Snapshot(ctx)
	if err != nil || len(w.Commerce.Messages) != 1 {
		t.Fatal("registration SMS was not queued once", err)
	}
	m := w.Commerce.Messages[0]
	if m.Event != "order.accepted" || m.Status != commerce.MessageAwaitingSMSTemplate || m.SMS == nil ||
		m.SMS.Values["order_number"] != p.Number || !strings.Contains(m.SMS.Values["items"], "× 1") || m.RecipientUserID != h.buyer.ID {
		t.Fatal("registration SMS did not preserve the order snapshot", m)
	}
	noDelivery := messageSenderFunc(func(context.Context, commerce.Message) backoffice.MessageResult {
		t.Fatal("a message without a template was sent")
		return backoffice.MessageResult{}
	})
	if n, err := h.s.RunMessageWorkerOnce(ctx, noDelivery); n != 0 || err != nil {
		t.Fatal("unconfigured queue", n, err)
	}
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, input, h.key()); err != nil {
		t.Fatal(err)
	}
	sent := map[string]int32{}
	sender := messageSenderFunc(func(_ context.Context, m commerce.Message) backoffice.MessageResult {
		if m.SMS == nil || m.SMS.Delivery == nil || m.SMS.Delivery.Parameters[0] != (commerce.SMSValue{Name: "ORDERID", Value: p.Number}) {
			t.Fatal("missing order values in outbound payload", m)
		}
		if m.SMS.Delivery.TemplateID == 32 && m.SMS.Delivery.Parameters[1].Value != m.SMS.Values["status"] {
			t.Fatal("generic template did not include the order status")
		}
		sent[m.Event] = m.SMS.Delivery.TemplateID
		return backoffice.MessageResult{Outcome: "accepted", ProviderID: "9002"}
	})
	if n, err := h.s.RunMessageWorkerOnce(ctx, sender); n != 1 || err != nil || sent["order.accepted"] != 32 {
		t.Fatal("customer template did not wake the queue", sent, n, err)
	}
	override := backoffice.OrderSMSTemplateInput{Event: "deposit.approved", Version: 1, TemplateID: "33",
		Parameters: []commerce.OrderSMSParameter{{Name: "ORDERID", Field: "order_number"}}}
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, override, h.key()); err != nil {
		t.Fatal(err)
	}
	h.approve(t, h.deposit(t, h.buyer, p.ID, "card-transfer", "150000", "SMS-TEMPLATE"))
	if _, err := h.s.RunMessageWorkerOnce(ctx, sender); err != nil || sent["deposit.approved"] != 33 {
		t.Fatal("event-specific template did not override the shared template", sent, err)
	}
	w, err = h.repo.Snapshot(ctx)
	if err != nil || w.Commerce.Messages[0].Status != "sent" || w.Commerce.Messages[0].SMS.Delivery != nil {
		t.Fatal("the provider payload should be transient and the result durable", err)
	}
}
