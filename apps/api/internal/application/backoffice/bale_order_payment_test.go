package backoffice

import (
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestBaleOrderRegistrationDistinguishesVerifiedPayment(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name, want string
		paid       bool
	}{
		{"unpaid", "در انتظار تأیید پرداخت", false},
		{"paid", "پرداخت تأیید شده است", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := Workspace{Commerce: &commerce.State{Integrations: &commerce.Integrations{Bale: commerce.BaleSettings{
				Enabled: true, ChatID: "-100", BackofficeURL: "https://panel.example.test", Events: []string{"order.accepted", "order.paid"},
			}}}}
			p := commerce.Purchase{ID: "order-id", Number: 1014, UserID: "private-customer-id"}
			if tc.paid {
				p.ConfirmedAt = &now
			}
			enqueueBaleEvent(&w, p, "same-event", "order.accepted", "", now)
			enqueueBaleEvent(&w, p, "same-event", "order.accepted", "", now)
			if len(w.Commerce.Messages) != 1 {
				t.Fatal("replayed event")
			}
			msg := w.Commerce.Messages[0].Text
			if !strings.Contains(msg, tc.want) || !strings.Contains(msg, "https://panel.example.test/orders/order-id") || strings.Contains(msg, p.UserID) {
				t.Fatal(msg)
			}
			enqueueBaleEvent(&w, p, "payment", "order.paid", "", now)
			if len(w.Commerce.Messages) != 2 || w.Commerce.Messages[1].Event != "order.paid" {
				t.Fatal("payment event was not distinct")
			}
		})
	}
}
