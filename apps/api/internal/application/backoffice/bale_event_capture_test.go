package backoffice

import (
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
	"github.com/cherriva/marketplace/apps/api/internal/domain/support"
	"strings"
	"testing"
	"time"
)

func TestBaleSelectedEventsAndSupplyCasePrivacy(t *testing.T) {
	w := Workspace{Commerce: &commerce.State{Integrations: &commerce.Integrations{Bale: commerce.BaleSettings{Enabled: true, ChatID: "-100", BackofficeURL: "https://panel.example.test", Events: []string{"supply.exception", "order.accepted", "fulfillment.ship", "fulfillment.deliver", "request.created", "order.paid"}}}, Purchases: []commerce.Purchase{{ID: "p", Number: 1014, QuoteID: "q", UserID: "private-user"}}, Quotes: []commerce.Quote{{ID: "q", Total: 100000}}}, Orders: []orders.Order{{ID: "o", PurchaseID: "p", StoreID: "store-one", StoreDisplayName: "فروشگاه نمونه"}}}
	before := messageEventIDs(w)
	w.Cases = append(w.Cases, support.Case{ID: "case", Kind: "عدم تأمین", OrderID: "o", Reason: "شماره و آدرس خصوصی نباید ارسال شود"}, support.Case{ID: "other-case", Kind: "کسری بسته", OrderID: "o"})
	enqueueCommerceMessages(&w, before, time.Now())
	if len(w.Commerce.Messages) != 1 {
		t.Fatal("wrong case event count", len(w.Commerce.Messages))
	}
	m := w.Commerce.Messages[0]
	if strings.Contains(m.Text, "خصوصی") || strings.Contains(m.Text, "private-user") || !strings.Contains(m.Text, "1014") || !strings.Contains(m.Text, "10000") {
		t.Fatal("payload")
	}
	enqueueCommerceMessages(&w, before, time.Now())
	if len(w.Commerce.Messages) != 1 {
		t.Fatal("duplicate case message")
	}
	for i, event := range []string{"order.accepted", "order.paid", "fulfillment.ship", "fulfillment.deliver", "request.created"} {
		before = messageEventIDs(w)
		w.Commerce.Purchases[0].Events = append(w.Commerce.Purchases[0].Events, commerce.OrderEvent{ID: event, Action: event, OrderID: "o"})
		enqueueCommerceMessages(&w, before, time.Now())
		if len(w.Commerce.Messages) != i+2 {
			t.Fatal("selected event", event, len(w.Commerce.Messages))
		}
	}
	before = messageEventIDs(w)
	w.Commerce.Purchases[0].Events = append(w.Commerce.Purchases[0].Events, commerce.OrderEvent{ID: "fund", Action: "deposit.approved"})
	enqueueCommerceMessages(&w, before, time.Now())
	if len(w.Commerce.Messages) != 6 {
		t.Fatal("funding created extra event")
	}
}
