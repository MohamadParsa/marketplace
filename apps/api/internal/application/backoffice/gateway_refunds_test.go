package backoffice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

type refundRoundTripper func(*http.Request) (*http.Response, error)

func (f refundRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestDigipayRefundNeverConfusesAcceptedWithCompleted(t *testing.T) {
	f := commerce.PaymentRefund{ID: "merchant-attempt-fixture", OnlineAmount: 12000}
	a := &commerce.PaymentAttempt{Gateway: &commerce.GatewayAttempt{Plan: "loan", TrackingCode: "fixture-sale"}}
	wanted := "refund-" + hashToken(f.ID)[:32]
	var posts, checks int
	client := &http.Client{Transport: refundRoundTripper(func(req *http.Request) (*http.Response, error) {
		r := httptest.NewRecorder()
		if req.URL.Path == "/oauth/token" {
			fmt.Fprint(r, `{"access_token":"synthetic"}`)
			return r.Result(), nil
		}
		if req.Header.Get("Authorization") != "Bearer synthetic" || req.URL.Query().Get("type") != "5" {
			t.Fatalf("incorrect refund authorization or type: %s", req.URL)
		}
		if req.Method == http.MethodPost {
			posts++
			var body struct {
				ProviderID       string
				Amount           int64
				SaleTrackingCode string
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.ProviderID != wanted || body.Amount != 12000 || body.SaleTrackingCode != "fixture-sale" {
				t.Fatalf("original payment not tied to refund: %+v %v", body, err)
			}
			return nil, errors.New("response lost after submission")
		}
		if !strings.HasSuffix(req.URL.Path, "/"+wanted) {
			t.Fatalf("inquiry did not use idempotent refund reference: %s", req.URL)
		}
		checks++
		status := 2
		if checks > 1 {
			status = 0
		}
		fmt.Fprintf(r, `{"providerId":%q,"trackingCode":"refund-receipt","status":%d,"result":{"status":0}}`, wanted, status)
		return r.Result(), nil
	})}
	c := gatewayConnection{BaseURL: "https://fixture.invalid"}
	first := digipayRefund(context.Background(), client, c, a, f, true)
	if first.status != "pending" || first.reference != "refund-receipt" {
		t.Fatalf("first result: %+v", first)
	}
	second := digipayRefund(context.Background(), client, c, a, f, false)
	if second.status != "completed" || second.reference != "refund-receipt" || posts != 1 || checks != 2 {
		t.Fatalf("second result: %+v, POSTs %d inquiries %d", second, posts, checks)
	}
}

func TestTorobRefundFullCancelSeesSettledAndRefundedAsDifferentStates(t *testing.T) {
	f := commerce.PaymentRefund{ID: "fixture-refund", OnlineAmount: 10000}
	a := &commerce.PaymentAttempt{ID: "fixture-attempt", Gateway: &commerce.GatewayAttempt{ProviderAmount: 10000, ResponseToken: "fixture-payment", RequestToken: "fixture-transaction"}}
	p := &commerce.Purchase{ID: "fixture-purchase", QuoteID: "fixture-quote"}
	workspace := &Workspace{Commerce: &commerce.State{Quotes: []commerce.Quote{{ID: p.QuoteID}}}}
	var posts, checks int
	client := &http.Client{Transport: refundRoundTripper(func(req *http.Request) (*http.Response, error) {
		r := httptest.NewRecorder()
		switch {
		case strings.HasSuffix(req.URL.Path, "/token"):
			fmt.Fprint(r, `{"access_token":"fixture-safir-refund-token"}`)
		case strings.HasSuffix(req.URL.Path, "/cancel"):
			posts++
			var input struct{ PaymentToken string }
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil || input.PaymentToken != a.Gateway.ResponseToken {
				t.Fatalf("invalid cancel target: %+v %v", input, err)
			}
			fmt.Fprint(r, `{"successful":true,"response":{"transactionId":"fixture-transaction"}}`)
		case strings.HasSuffix(req.URL.Path, "/status"):
			checks++
			status := "SETTLE"
			if checks > 1 {
				status = "REVERT"
			}
			fmt.Fprintf(r, `{"successful":true,"response":{"status":%q,"transactionId":"fixture-transaction","amount":10000}}`, status)
		default:
			t.Fatalf("unexpected endpoint %s", req.URL)
		}
		return r.Result(), nil
	})}
	c := gatewayConnection{BaseURL: "https://torob-fixture.invalid", TorobCredentials: map[string]string{"client_id": "refund-unit-test"}}
	first := torobPayRefund(context.Background(), client, c, workspace, p, a, f, true)
	if first.status != "pending" {
		t.Fatalf("cancel acceptance incorrectly confirmed refund: %+v", first)
	}
	second := torobPayRefund(context.Background(), client, c, workspace, p, a, f, false)
	if second.status != "completed" || posts != 1 || checks != 2 {
		t.Fatalf("wrong result: %+v %d %d", second, posts, checks)
	}
}

func TestTorobPartialRefundKeepsOnlyRemainingItemsAndShipping(t *testing.T) {
	q := commerce.Quote{ID: "q", Total: 25000, Subtotal: 20000, ShippingTotal: 5000,
		Address: commerce.Address{Recipient: "تست", Street: "نشانی ساختگی", City: "تهران", Province: "تهران", PostalCode: "1234567890"},
		Lines:   []commerce.LineSnapshot{{OfferID: "offer", ProductID: "product", StoreID: "store", Name: "کالای آزمایشی", Quantity: 2, UnitPrice: 10000}},
	}
	p := commerce.Purchase{ID: "p", QuoteID: "q", UserID: "buyer", OrderIDs: []string{"order"}}
	w := Workspace{
		Users:      []User{{ID: "buyer", Phone: "09120000000"}},
		Products:   []catalog.Product{{ID: "product", CategoryID: "category"}},
		Categories: []catalog.Category{{ID: "category", Name: "دستهٔ آزمایشی"}},
		Orders:     []orders.Order{{ID: "order", CheckoutID: "p", StoreID: "store", Items: []orders.Item{{ID: "item", OfferID: "offer", Quantity: 2}}}},
		Commerce:   &commerce.State{Quotes: []commerce.Quote{q}, Purchases: []commerce.Purchase{p}},
	}
	a := commerce.PaymentAttempt{ID: "attempt", Amount: 25000, Gateway: &commerce.GatewayAttempt{Provider: torobPayProvider, ProviderAmount: 25000, ResponseToken: "test-payment"}}
	f := commerce.PaymentRefund{Result: commerce.OrderRefund{Adjustments: []commerce.RefundAdjustment{{OrderID: "order", ItemID: "item", UnitIndices: []int{1}, Net: 10000}}}}
	action, target, body := torobRefundRequest(&w, &p, &a, &q, f, 10000)
	if action != "update" || target != 15000 || body["paymentToken"] != "test-payment" || body["paymentMethodTypeDto"] != "ONLINE_CREDIT" {
		t.Fatalf("plan did not identify remaining provider amount: %s %d %+v", action, target, body)
	}
	cart := body["cartList"].([]map[string]any)[0]
	remaining := cart["cartItems"].([]map[string]any)
	if len(remaining) != 1 || remaining[0]["count"] != 1 || cart["shippingAmount"] != int64(5000) {
		t.Fatalf("incorrect remaining cart: %+v", cart)
	}
	q.Discount = &commerce.DiscountUsage{Amount: 1000}
	if action, _, _ := torobRefundRequest(&w, &p, &a, &q, f, 10000); action != "" {
		t.Fatal("sent partial update for an order with a discount")
	}
}
