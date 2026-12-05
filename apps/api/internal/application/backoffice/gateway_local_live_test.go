package backoffice_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type liveGatewayTransport func(*http.Request) (*http.Response, error)

func (f liveGatewayTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func paymentReply(httpCode int, body string) *http.Response {
	return &http.Response{StatusCode: httpCode, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestDigipayLiveLoanFromLocalUsesOfficialTicketAndVerifiesExactlyOnce(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	cfg := enableDigipayFixture(t, h)
	configureGatewayKey(t, h)
	cfg.Values["environment"] = "local-live"
	if _, e := h.s.SaveGatewaySettings(ctx, h.admin, cfg, h.key()); e == nil {
		t.Fatal("live Digipay did not require API user credentials")
	}
	cfg.Credentials = map[string]string{"client_id": "fixture-client", "client_secret": "fixture-secret", "username": "fixture-api-user", "api_password": "fixture-api-password"}
	raw, e := h.s.SaveGatewaySettings(ctx, h.admin, cfg, h.key())
	saved := decodeCommerce[backoffice.GatewaySettingsView](t, raw, e)
	if !saved.ExecutionReady {
		t.Fatal("live Digipay is not available in a local review")
	}
	authRequests, requests, verifies := 0, 0, 0
	var providerID string
	responseMode := "accepted"
	backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: liveGatewayTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.mydigipay.com" {
			t.Fatal("Digipay API host mismatch")
		}
		switch r.URL.Path {
		case "/digipay/api/oauth/token":
			authRequests++
			id, secret, ok := r.BasicAuth()
			if !ok || id != "fixture-client" || secret != "fixture-secret" || r.ParseMultipartForm(4096) != nil ||
				r.FormValue("grant_type") != "password" || r.FormValue("username") != "fixture-api-user" || r.FormValue("password") != "fixture-api-password" {
				t.Fatal("Digipay OAuth contract mismatch")
			}
			return paymentReply(200, `{"access_token":"fixture-bearer","refresh_token":"fixture-refresh","token_type":"bearer","expires_in":900}`), nil
		case "/digipay/api/tickets/business":
			requests++
			var body struct {
				ProviderID, CellNumber, CallbackURL string
				Amount                              int64
				Basket                              struct {
					ID    string `json:"basketId"`
					Items []struct {
						ProductCode string
						Brand       string
						ProductType int
						Count       int
					}
				} `json:"basketDetailsDto"`
			}
			if e := json.NewDecoder(r.Body).Decode(&body); e != nil || body.Amount != 1280000 || !strings.HasPrefix(body.CallbackURL, "http://localhost:5197/payments/digipay/callback?attempt=") ||
				len(body.CellNumber) != 11 || r.URL.Query().Get("type") != "11" || r.Header.Get("Authorization") != "Bearer fixture-bearer" || r.Header.Get("Agent") != "WEB" ||
				len(body.Basket.ID) != 30 || len(body.Basket.Items) != 1 || body.Basket.Items[0].ProductCode == "" || body.Basket.Items[0].Count != 1 || body.Basket.Items[0].ProductType != 1 {
				t.Fatal("ticket payload mismatch", e)
			}
			providerID = body.ProviderID
			return paymentReply(200, `{"result":{"status":0},"ticket":"v2:fixture-ticket","redirectUrl":"https://www.mydigipay.com/web-pay/tgs/v2:fixture-ticket"}`), nil
		case "/digipay/api/purchases/verify":
			verifies++
			var body map[string]string
			if e := json.NewDecoder(r.Body).Decode(&body); e != nil || body["providerId"] != providerID || body["trackingCode"] != "81880002944123456789" || r.URL.Query().Get("type") != "5" {
				t.Fatal("verify payload mismatch", e)
			}
			if responseMode == "unknown" {
				return paymentReply(422, `{"result":{"status":9011,"message":"Provider still checking"}}`), nil
			}
			return paymentReply(200, fmt.Sprintf(`{"result":{"status":0},"providerId":%q,"trackingCode":%q,"amount":1280000,"paymentGateway":4}`, providerID, body["trackingCode"])), nil
		}
		t.Fatal("unexpected provider path", r.URL.Path)
		return nil, nil
	})})
	h.add(t, h.buyer, "offer1", 1)
	in := h.v2Input(t, h.buyer)
	in.PaymentMethodID = "gateway:digipay:bnpl_4"
	if _, e = h.s.PreviewCheckout(ctx, h.buyer, in); e == nil {
		t.Fatal("ambiguous BNPL plan was presented as live")
	}
	in.PaymentMethodID = "gateway:digipay:loan"
	q := h.v2Quote(t, h.buyer, in)
	if !q.PaymentMethod.GatewayLocalLive {
		t.Fatal("local live marker not exposed in checkout")
	}
	purchase := h.v2Accept(t, h.buyer, q)
	start, e := h.s.StartGatewayPayment(ctx, h.buyer, purchase.ID, backoffice.GatewayStartInput{RequestHost: "localhost:5197"}, h.key())
	if e != nil || requests != 1 || start.RedirectURL != "https://www.mydigipay.com/web-pay/tgs/v2:fixture-ticket" {
		t.Fatal("official browser redirect missing", e, start.PaymentStatus)
	}
	cb := backoffice.DigipayLiveCallback{Result: "SUCCESS", Amount: "1280000", Tracking: "81880002944123456789", ProviderID: providerID, Type: "5"}
	bad := cb
	bad.Type = "13"
	ret, e := h.s.RecordDigipayLiveCallback(ctx, start.AttemptID, "localhost:5197", bad)
	if e != nil || ret.Outcome != "verification-error" || verifies != 0 {
		t.Fatal("wrong purchase type verified", e, ret)
	}
	if _, e = h.s.RecordDigipayLiveCallback(ctx, start.AttemptID, "unexpected.example.test", cb); e == nil || verifies != 0 {
		t.Fatal("wrong callback host accepted", e)
	}
	responseMode = "unknown"
	ret, e = h.s.RecordDigipayLiveCallback(ctx, start.AttemptID, "localhost:5197", cb)
	if e != nil || ret.Outcome != "pending" || verifies != 1 {
		t.Fatal("unknown verify status not retained", ret, e)
	}
	orders, e := h.s.ReadPurchases(ctx, h.buyer, purchase.ID)
	if e != nil || !strings.Contains(orders[0].GatewayErrorMessage, "9011") || orders[0].PaymentStatus != "pending" {
		t.Fatal("missing user-visible Digipay result", e)
	}
	responseMode = "accepted"
	for i := 0; i < 2; i++ {
		if _, e = h.s.RecordDigipayLiveCallback(ctx, start.AttemptID, "localhost:5197", cb); e != nil {
			t.Fatal(e)
		}
	}
	orders, e = h.s.ReadPurchases(ctx, h.buyer, purchase.ID)
	if e != nil || verifies != 2 || authRequests != 3 || orders[0].PaymentStatus != "paid" || orders[0].GatewayErrorMessage != "" {
		t.Fatal("payment was not applied exactly once", e)
	}
	if _, e := h.s.TestDigipayConnection(ctx, h.ops); e != backoffice.ErrForbidden {
		t.Fatal("connection check permission missing", e)
	}
	check, e := h.s.TestDigipayConnection(ctx, h.admin)
	data, _ := json.Marshal(check)
	if e != nil || !check.Connected || check.HTTPStatus != 200 || strings.Contains(string(data), "fixture-bearer") ||
		requests != 1 || verifies != 2 || authRequests != 4 {
		t.Fatal("connection check made a transaction, exposed token, or failed", e)
	}
	state, _ := h.repo.Snapshot(ctx)
	if len(state.Commerce.Entries) != 0 || len(state.Commerce.Messages) != 0 {
		t.Fatal("external credit entered wallet or triggered announcements")
	}
	calls, e := h.s.GatewayDiagnostics(ctx, h.admin, purchase.ID, start.AttemptID)
	if e != nil {
		t.Fatal(e)
	}
	trace, _ := json.Marshal(calls)
	for _, secret := range []string{"fixture-secret", "fixture-api-user", "fixture-api-password", "fixture-bearer", "fixture-refresh"} {
		if strings.Contains(string(trace), secret) {
			t.Fatal("credential leaked in gateway diagnostics")
		}
	}
	for _, key := range []string{`"oauth"`, `"request"`, `"verify"`, `"callback"`, `"redirect"`, "9011", "Provider still checking"} {
		if !strings.Contains(string(trace), key) {
			t.Fatal("missing gateway trace", key)
		}
	}
}

func TestZibalRealLocalUsesConfiguredOriginAndKeepsProviderErrors(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	if e := h.s.ConfigureGatewayCallbackBase("http://localhost:5197", true); e != nil {
		t.Fatal(e)
	}
	input := backoffice.GatewaySettingsInput{Provider: "zibal", Name: "زیبال", Active: true, MinToman: "0", AllCategories: true, AllowWalletTopup: true,
		Values: map[string]string{"environment": "local-live"}, Credentials: map[string]string{"merchant_id": "fixture-merchant-private"}}

	if e := h.s.ConfigureGatewayCallbackBase("https://checkout.example.test", false); e != nil {
		t.Fatal(e)
	}
	if _, e := h.s.SaveGatewaySettings(ctx, h.admin, input, h.key()); e == nil {
		t.Fatal("production enabled the local live mode")
	}
	if e := h.s.ConfigureGatewayCallbackBase("https://checkout.example.test", true); e != nil {
		t.Fatal(e)
	}
	if _, e := h.s.SaveGatewaySettings(ctx, h.admin, input, h.key()); e != nil {
		t.Fatal(e)
	}
	checkout := backoffice.WalletGatewayStartInput{MethodID: "gateway:zibal", AmountToman: "1000", RequestHost: "localhost:5197"}
	if _, e := h.s.StartWalletGatewayPayment(ctx, h.buyer, checkout, h.key()); e != backoffice.ErrGatewayCallbackUnavailable {
		t.Fatal("wrong browser origin accepted", e)
	}
	checkout.RequestHost = "checkout.example.test"
	calls := 0
	backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: liveGatewayTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Fatal(e)
		}
		if r.URL.Path == "/v1/verify" {
			if body["trackId"] != float64(99881122) {
				t.Fatal("wrong verification token")
			}
			return paymentReply(200, `{"result":202,"status":5,"message":"insufficient balance"}`), nil
		}
		if r.URL.String() != "https://gateway.zibal.ir/v1/request" ||
			body["merchant"] != "fixture-merchant-private" || !strings.HasPrefix(fmt.Sprint(body["callbackUrl"]), "https://checkout.example.test/payments/zibal/callback?attempt=") {
			t.Fatal("real Zibal contract mismatch")
		}
		if calls == 3 {
			return paymentReply(200, `{"result":100,"trackId":99881122,"message":"success"}`), nil
		}
		code := 115
		if calls == 2 {
			code = 1943
		}
		return paymentReply(200, `{"result":`+strconv.Itoa(code)+`,"message":"provider error"}`), nil
	})})
	for _, code := range []string{"115", "1943"} {
		started, e := h.s.StartWalletGatewayPayment(ctx, h.buyer, checkout, h.key())
		if e != nil || !strings.Contains(started.ErrorMessage, code) || started.RedirectURL != "" || started.PaymentStatus != "gateway-error" {
			t.Fatal("Zibal error not visible", e, started)
		}
	}
	started, e := h.s.StartWalletGatewayPayment(ctx, h.buyer, checkout, h.key())
	if e != nil || started.RedirectURL != "https://gateway.zibal.ir/start/99881122" {
		t.Fatal("real Zibal redirect absent", e)
	}
	ret, e := h.s.CompleteGatewayPayment(ctx, "zibal", started.AttemptID, "99881122")
	if e != nil || ret.Outcome != "failed" {
		t.Fatal("bank failure must return explicitly", ret, e)
	}
	if wallet := h.wallet(t, h.buyer); wallet.BalanceToman != "0" || !strings.Contains(wallet.GatewayTopups[0].ErrorMessage, "موجودی کارت کافی نیست") {
		t.Fatal("decline reached wallet or was not user-readable")
	}
}
