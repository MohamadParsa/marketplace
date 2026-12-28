package backoffice

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type torobPayTransport func(*http.Request) (*http.Response, error)

func (fn torobPayTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestTorobPayCartIncludesGatewayMarkup(t *testing.T) {
	w := &Workspace{
		Products:   []catalog.Product{{ID: "product", CategoryID: "category"}},
		Categories: []catalog.Category{{ID: "category", Name: "کالای آزمایشی"}},
		Users:      []User{{ID: "buyer", Phone: "09000000111"}},
	}
	q := &commerce.Quote{
		ID: "quote", Subtotal: 1_000_000, ShippingTotal: 200_000, Total: 1_180_000, GatewayMarkup: 23_600,
		Discount: &commerce.DiscountUsage{Amount: 20_000},
		Lines:    []commerce.LineSnapshot{{ProductID: "product", OfferID: "offer", Name: "نمونه", Quantity: 1, UnitPrice: 1_000_000}},
		Address:  commerce.Address{Recipient: "خریدار نمونه", Street: "خیابان نمونه", City: "تهران", Province: "تهران", PostalCode: "1234567890"},
	}
	attempt := &commerce.GatewayAttempt{ProviderAmount: 1_203_600, Markup: 23_600}
	payload := torobPayOrder(w, q, &commerce.Purchase{UserID: "buyer"}, attempt)
	if payload == nil || payload["amount"] != attempt.ProviderAmount {
		t.Fatal("Torob Pay rejected the marked-up cart")
	}
	cart := payload["cartList"].([]map[string]any)[0]
	items := cart["cartItems"].([]map[string]any)
	if cart["totalAmount"] != attempt.ProviderAmount || len(items) != 2 || items[1]["amount"] != int64(attempt.Markup) {
		t.Fatalf("cart total and markup line do not match the amount: %+v", cart)
	}
}

func TestTorobPayProviderAuthenticatesChecksEligibilityAndSettlesMatchingPayment(t *testing.T) {
	c := gatewayConnection{BaseURL: torobPayBaseURL, Environment: "production", TorobPaymentType: "ONLINE_CREDIT",
		TorobCredentials: map[string]string{"client_id": "test-client", "client_secret": "fixture-secret", "username": "fixture-user", "api_password": "fixture-password"}}
	a := &commerce.GatewayAttempt{RequestToken: "fixture-order", ProviderAmount: 1200000, TorobCanSettle: true,
		TorobOrder: map[string]any{"address": "fixture-private-address", "registration_phone_number": "09000000111", "amount": int64(1200000)}}
	var paths []string
	statusBody := `{"successful":true,"response":{"status":"PENDING","amount":1200000,"transactionId":"fixture-order"}}`
	client := &http.Client{Transport: torobPayTransport(func(req *http.Request) (*http.Response, error) {
		t.Helper()
		if req.URL.Host != "cpg.torobpay.com" {
			t.Fatal("unexpected external host", req.URL.Host)
		}
		path := req.URL.Path
		paths = append(paths, path)
		body := ""
		if path != "/api/online/v1/oauth/token" && req.Header.Get("Authorization") != "Bearer fixture-access-token" {
			t.Fatal("missing bearer token")
		}
		switch path {
		case "/api/online/v1/oauth/token":
			user, secret, ok := req.BasicAuth()
			var fields map[string]string
			if err := json.NewDecoder(req.Body).Decode(&fields); err != nil || !ok || user != "test-client" ||
				secret != "fixture-secret" || fields["username"] != "fixture-user" || fields["password"] != "fixture-password" {
				t.Fatal("incorrect OAuth request")
			}
			body = `{"access_token":"fixture-access-token"}`
		case "/api/online/offer/v1/eligible":
			if req.Method != "GET" || req.URL.Query().Get("amount") != "1200000" {
				t.Fatal("eligibility amount was not sent in rial")
			}
			body = `{"successful":true,"response":{"eligible":true}}`
		case "/api/online/payment/v1/token":
			var input map[string]any
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil || input["paymentMethodTypeDto"] != "ONLINE_CREDIT" ||
				input["amount"] != float64(1200000) || input["address"] != "fixture-private-address" {
				t.Fatal("incorrect payment payload")
			}
			body = `{"successful":true,"response":{"paymentToken":"fixture-payment-token","paymentPageUrl":"https://pay.torobpay.com/checkout"}}`
		case "/api/online/payment/v1/status":
			if req.Method != "GET" || req.URL.Query().Get("paymentToken") != "fixture-payment-token" {
				t.Fatal("status request did not use the saved provider token")
			}
			body = statusBody
		case "/api/online/payment/v1/verify", "/api/online/payment/v1/settle":
			var input map[string]string
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil || input["paymentToken"] != "fixture-payment-token" {
				t.Fatal("verification did not use the saved payment token")
			}
			body = `{"successful":true,"response":{"transactionId":"fixture-order"}}`
		default:
			t.Fatal("unexpected endpoint", path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ctx := context.Background()
	adapter := torobPayAdapter{}
	token, call, err := adapter.request(ctx, client, c, a)
	if err != nil || token != "fixture-payment-token" || a.ProviderRedirect != "https://pay.torobpay.com/checkout" {
		t.Fatal("provider session not created", err)
	}
	calls := &commerce.GatewayAttempt{}
	appendGatewayCall(calls, call)
	a.ResponseToken = token
	ref, call, err := adapter.verify(ctx, client, c, a)
	if err != nil || ref != "fixture-order" {
		t.Fatal("payment was not definitively settled", err)
	}
	appendGatewayCall(calls, call)
	want := []string{"/api/online/v1/oauth/token", "/api/online/offer/v1/eligible", "/api/online/payment/v1/token",
		"/api/online/v1/oauth/token", "/api/online/payment/v1/status", "/api/online/payment/v1/verify", "/api/online/payment/v1/settle"}
	if !reflect.DeepEqual(paths, want) || len(calls.Calls) != len(want) {
		t.Fatal("unexpected provider calls", paths)
	}
	raw, _ := json.Marshal(calls.Calls)
	for _, private := range []string{"fixture-password", "fixture-secret", "fixture-access-token", "fixture-payment-token", "09000000111", "fixture-private-address"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("provider diagnostics included private data")
		}
	}
	paths = nil
	statusBody = `{"successful":true,"response":{"status":"SETTLE","amount":1200001,"transactionId":"fixture-order"}}`
	if _, _, err := adapter.verify(ctx, client, c, a); err == nil || len(paths) != 2 {
		t.Fatal("mismatched transaction was accepted or settled", err, paths)
	}
	paths = nil
	statusBody = `{"successful":true,"response":{"status":"SETTLE","amount":1200000,"transactionId":"fixture-order"}}`
	if got, _, err := adapter.verify(ctx, client, c, a); err != nil || got != "fixture-order" || len(paths) != 2 {
		t.Fatal("already-settled transaction was written again", err, paths)
	}
	if torobPayRedirectURL("https://torobpay.com.attacker.example/pay") != "" {
		t.Fatal("unexpected redirect host accepted")
	}
}

func TestTorobPayConnectionReportsMerchantNotFound(t *testing.T) {
	for _, code := range []string{`1017`, `"1017"`} {
		client := &http.Client{Transport: torobPayTransport(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodPost || req.URL.Path != "/api/online/v1/oauth/token" {
				t.Fatal("connection test must stop after authentication")
			}
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(
				`{"successful":false,"errorData":{"errorCode":` + code + `,"message":"invalid merchant"}}`,
			))}, nil
		})}
		_, call, err := torobPayLogin(context.Background(), client, gatewayConnection{BaseURL: torobPayBaseURL})
		if err == nil || !strings.Contains(call.CustomerMessage, "1017") || !strings.Contains(call.CustomerMessage, "پذیرنده") {
			t.Fatalf("missing provider code or message: %s (%v)", call.CustomerMessage, err)
		}
	}
}
