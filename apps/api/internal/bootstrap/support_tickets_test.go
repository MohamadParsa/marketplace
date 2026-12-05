package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
	"github.com/cherriva/marketplace/apps/api/internal/domain/support"
)

func supportTestRequest(t *testing.T, h http.Handler, token, method, path string, input any, key string, want int, out any) []byte {
	t.Helper()
	var body []byte
	if input != nil {
		body, _ = json.Marshal(input)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, r)
	if rr.Code != want {
		t.Fatalf("%s %s got %d want %d: %s", method, path, rr.Code, want, rr.Body)
	}
	if headers := rr.Header().Get("Cache-Control"); !strings.Contains(headers, "no-store") {
		t.Fatalf("cached private response: %s", headers)
	}
	if out != nil {
		if err := json.Unmarshal(rr.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	return rr.Body.Bytes()
}

func TestSupportTicketsHTTPPrivateConversationAndOrderIntegrity(t *testing.T) {
	ctx := context.Background()
	seed := commerceSeed()
	seed.Commerce.Purchases = []commerce.Purchase{
		{ID: "p-first", UserID: "support", Number: 1014, Status: "pending", Version: 1, OrderIDs: []string{"s-first", "s-second"}},
		{ID: "p-other", UserID: "finance", Number: 1015, Status: "pending", Version: 1, OrderIDs: []string{"s-foreign"}},
	}
	seed.Orders = []orders.Order{
		{ID: "s-first", PurchaseID: "p-first", Status: "pending", Version: 1, Items: []orders.Item{{ID: "first-item", Name: "کالای یک", Quantity: 1, UnitPrice: 12000}}},
		{ID: "s-second", PurchaseID: "p-first", Status: "pending", Version: 1, Items: []orders.Item{{ID: "second-item", Name: "کالای دو", Quantity: 1, UnitPrice: 13000}}},
		{ID: "s-foreign", PurchaseID: "p-other", Status: "pending", Version: 1, Items: []orders.Item{{ID: "foreign-item", Name: "کالای دیگر", Quantity: 1, UnitPrice: 9000}}},
	}
	seed.Cases = []support.Case{{ID: "case-first", OrderID: "s-first", ItemID: "first-item", Kind: "عدم تأمین"}, {ID: "case-second", OrderID: "s-second", ItemID: "second-item", Kind: "کسری بسته"}}
	seed.Commerce.Integrations = &commerce.Integrations{Bale: commerce.BaleSettings{Enabled: true, ChatID: "-1001", BackofficeURL: "https://panel.example.test", Events: []string{"support.ticket.created", "support.ticket.customer-replied"}}}
	repo := backofficememory.New(seed)
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
	buyer := loginAt(t, h, "storefront", "09000000003")["token"].(string)
	other := loginAt(t, h, "storefront", "09000000004")["token"].(string)
	supportStaff := login(t, h, "09000000003")
	operations := login(t, h, "09000000002")
	const c = "/storefront/account/support-tickets"
	const b = "/backoffice/support-tickets"
	req := func(tok, method, path string, in any, key string, want int, out any) []byte {
		return supportTestRequest(t, h, tok, method, path, in, key, want, out)
	}
	req("", "GET", c, nil, "", 401, nil)
	req(operations, "GET", b, nil, "", 403, nil)
	req(buyer, "GET", b, nil, "", 401, nil)

	var general backoffice.TicketMutationResult
	generalIn := backoffice.CreateTicketInput{Subject: "پرسش محرمانه", Body: "PRIVATE-FIRST-BODY"}
	first := req(buyer, "POST", c, generalIn, "general", 200, &general)
	second := req(buyer, "POST", c, generalIn, "general", 200, nil)
	if !bytes.Equal(first, second) || general.Kind != support.TicketGeneral || general.Status != support.TicketNew {
		t.Fatal(general)
	}
	req(other, "GET", c+"/"+general.ID, nil, "", 404, nil)
	req(other, "POST", c+"/"+general.ID+"/reply", backoffice.TicketReplyInput{Version: 1, Body: "private"}, "other-reply", 404, nil)
	var others backoffice.TicketPage
	req(other, "GET", c, nil, "", 200, &others)
	if len(others.Tickets) != 0 {
		t.Fatal("other customer saw the ticket")
	}

	const ctxPath = "/storefront/account/orders/1014/support"
	var orderCtx backoffice.TicketOrderContext
	req(buyer, "GET", ctxPath, nil, "", 200, &orderCtx)
	req(other, "GET", ctxPath, nil, "", 404, nil)
	if len(orderCtx.Shipments) != 2 || orderCtx.PurchaseID != "p-first" || orderCtx.Shipments[1].Items[0].ID != "second-item" {
		t.Fatal(orderCtx)
	}
	for _, bad := range []backoffice.CreateTicketInput{
		{Subject: "رد", Body: "متن", PurchaseID: "p-other"},
		{Subject: "رد", Body: "متن", PurchaseID: "p-first", ShipmentID: "s-foreign"},
		{Subject: "رد", Body: "متن", PurchaseID: "p-first", ShipmentID: "s-second", ItemID: "first-item"},
	} {
		req(buyer, "POST", c, bad, "invalid-order", 404, nil)
	}
	var caseTicket, duplicate backoffice.TicketMutationResult
	orderIn := backoffice.CreateTicketInput{Subject: "پیگیری کالا", Body: "PRIVATE-ORDER-BODY", PurchaseID: "p-first", ShipmentID: "s-second", ItemID: "second-item"}
	req(buyer, "POST", c, orderIn, "order", 200, &caseTicket)
	orderIn.Body = "دوباره"
	req(buyer, "POST", c, orderIn, "duplicate-topic", 200, &duplicate)
	if !duplicate.Existing || duplicate.ID != caseTicket.ID || caseTicket.PurchaseNumber != "1014" {
		t.Fatal(caseTicket, duplicate)
	}
	var queue backoffice.TicketPage
	req(supportStaff, "GET", b+"?kind=order&q=1014", nil, "", 200, &queue)
	if len(queue.Tickets) != 1 || queue.Tickets[0].ID != caseTicket.ID {
		t.Fatal(queue)
	}
	var staff backoffice.TicketDetail
	req(supportStaff, "GET", b+"/"+caseTicket.ID, nil, "", 200, &staff)
	if len(staff.Cases) != 1 || staff.Cases[0].ID != "case-second" {
		t.Fatal(staff.Cases)
	}
	req(operations, "GET", b+"/"+caseTicket.ID, nil, "", 403, nil)
	req(supportStaff, "PATCH", b+"/"+caseTicket.ID, backoffice.TicketUpdateInput{Version: 1, Status: support.TicketInProgress, Assignee: "ops"}, "bad-assignee", 400, nil)
	req(supportStaff, "PATCH", b+"/"+caseTicket.ID, backoffice.TicketUpdateInput{Version: 1, Status: support.TicketInProgress, Assignee: "support"}, "assign", 200, nil)
	req(supportStaff, "POST", b+"/"+caseTicket.ID+"/reply", backoffice.TicketReplyInput{Version: 1, Body: "شیفت دیگر"}, "stale", 409, nil)
	req(supportStaff, "POST", b+"/"+caseTicket.ID+"/reply", backoffice.TicketReplyInput{Version: 2, Body: "پاسخ کارشناس"}, "staff-reply", 200, nil)
	var customer backoffice.TicketDetail
	raw := req(buyer, "GET", c+"/"+caseTicket.ID, nil, "", 200, &customer)
	if customer.Status != support.TicketWaiting || len(customer.Messages) != 2 || customer.Messages[1].Author != "support" || customer.Assignee != "" || bytes.Contains(raw, []byte("customer_id")) || bytes.Contains(raw, []byte("case-second")) {
		t.Fatal(customer)
	}
	reply := backoffice.TicketReplyInput{Version: 3, Body: "PRIVATE-CUSTOMER-REPLY"}
	req(buyer, "POST", c+"/"+caseTicket.ID+"/reply", reply, "customer-reply", 200, nil)
	req(buyer, "POST", c+"/"+caseTicket.ID+"/reply", reply, "customer-reply", 200, nil)
	req(supportStaff, "GET", b+"/"+caseTicket.ID, nil, "", 200, &staff)
	if len(staff.Messages) != 3 || staff.Status != support.TicketInProgress || staff.Version != 4 {
		t.Fatal(staff)
	}
	req(supportStaff, "PATCH", b+"/"+caseTicket.ID, backoffice.TicketUpdateInput{Version: 4, Status: support.TicketClosed, Assignee: "support"}, "close", 200, nil)
	req(buyer, "POST", c+"/"+caseTicket.ID+"/reply", backoffice.TicketReplyInput{Version: 5, Body: "بسته"}, "closed-reply", 409, nil)

	state, err := repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seed.Commerce.Purchases, state.Commerce.Purchases) || !reflect.DeepEqual(seed.Orders, state.Orders) {
		t.Fatal("ticket flow changed order, shipment, or amount")
	}
	if len(state.Commerce.Messages) != 3 {
		t.Fatalf("queued %d messages; expected 3", len(state.Commerce.Messages))
	}
	for _, m := range state.Commerce.Messages {
		if m.Channel != "bale" || !strings.Contains(m.Text, "https://panel.example.test/support-tickets/") || strings.Contains(m.Text, "PRIVATE") || strings.Contains(m.Text, "محرمانه") || strings.Contains(m.Text, "1014") {
			t.Fatal("unsupported fields in ticket payload")
		}
	}
}

func TestSupportConversationPersistsAcrossPostgresReopen(t *testing.T) {
	ctx := context.Background()
	repo, db := cachePostgres(t)
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error { *w = commerceSeed(); return nil }); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Environment: "test"}
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	buyer := loginAt(t, h, "storefront", "09000000003")["token"].(string)
	var created backoffice.TicketMutationResult
	const base = "/storefront/account/support-tickets"
	supportTestRequest(t, h, buyer, "POST", base, backoffice.CreateTicketInput{Subject: "موضوع آزمون", Body: "متن ماندگار"}, "persistence", 200, &created)
	fresh, err := reviewpostgres.New(ctx, db, backoffice.Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	h = bootstrap.NewHTTPHandlerWithRepository(cfg, fresh)
	buyer = loginAt(t, h, "storefront", "09000000003")["token"].(string)
	var saved backoffice.TicketDetail
	supportTestRequest(t, h, buyer, "GET", base+"/"+created.ID, nil, "", 200, &saved)
	if len(saved.Messages) != 1 || saved.Messages[0].Body != "متن ماندگار" {
		t.Fatal(saved)
	}
}
