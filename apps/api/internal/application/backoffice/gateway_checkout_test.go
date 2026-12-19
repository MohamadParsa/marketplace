package backoffice_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type gatewayFixtureSession struct {
	token, order string
	amount       int64
	paid         bool
	mismatch     bool
}
type gatewayFixture struct {
	t           *testing.T
	provider    string
	sessions    []*gatewayFixtureSession
	failRequest bool
	requests    int
}

func (f *gatewayFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	t := f.t
	t.Helper()
	var in struct {
		Merchant         string         `json:"merchant"`
		MerchantID       string         `json:"merchant_id"`
		TrackID          int64          `json:"trackId"`
		Authority        string         `json:"authority"`
		Amount           int64          `json:"amount"`
		OrderID          string         `json:"orderId"`
		ZibalCallback    string         `json:"callbackUrl"`
		ZarinpalCallback string         `json:"callback_url"`
		Currency         string         `json:"currency"`
		Metadata         map[string]any `json:"metadata"`
	}
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		t.Fatal(err)
	}
	write := func(body string) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: req}, nil
	}
	zibal := f.provider == "zibal"
	if zibal && (in.Merchant != "zibal" || req.URL.Host != "gateway.zibal.ir") ||
		!zibal && (in.MerchantID != gatewayTestMerchant || req.URL.Host != "sandbox.zarinpal.com") {
		t.Fatalf("wrong provider host or credentials for fixture: %s", req.URL)
	}
	switch req.URL.Path {
	case "/v1/request", "/pg/v4/payment/request.json":
		f.requests++
		if f.failRequest {
			f.failRequest = false
			return nil, fmt.Errorf("synthetic transport failure")
		}
		token := fmt.Sprintf("%d", 1000+len(f.sessions))
		callback := in.ZibalCallback
		order := in.OrderID
		if !zibal {
			token = fmt.Sprintf("S%035d", 1000+len(f.sessions))
			callback = in.ZarinpalCallback
			order, _ = in.Metadata["order_id"].(string)
			if in.Currency != "IRT" {
				t.Fatal("wrong currency", in.Currency)
			}
		}
		u, err := url.Parse(callback)
		if err != nil || u.Host != "localhost:5197" || u.Path != "/payments/"+f.provider+"/callback" || len(u.Query().Get("attempt")) < 40 || len(order) != 40 {
			t.Fatal("invalid correlation or origin", callback)
		}
		f.sessions = append(f.sessions, &gatewayFixtureSession{token: token, order: order, amount: in.Amount})
		if zibal {
			return write(fmt.Sprintf(`{"result":100,"trackId":%s,"message":"accepted"}`, token))
		}
		return write(fmt.Sprintf(`{"data":{"code":100,"authority":%q,"message":"accepted"},"errors":[]}`, token))
	case "/v1/verify", "/pg/v4/payment/verify.json":
		token := fmt.Sprint(in.TrackID)
		if !zibal {
			token = in.Authority
		}
		for i, s := range f.sessions {
			if s.token != token {
				continue
			}
			if !zibal && s.amount != in.Amount {
				t.Fatal("verify used a different amount")
			}
			if !s.paid {
				if zibal {
					return write(`{"result":202,"status":3,"message":"cancelled"}`)
				}
				return write(`{"data":[],"errors":{"code":-51,"message":"cancelled"}}`)
			}
			if zibal {
				amount := s.amount
				if s.mismatch {
					amount++
				}
				return write(fmt.Sprintf(`{"result":100,"status":1,"amount":%d,"refNumber":%d,"orderId":%q,"message":"paid","cardNumber":"sensitive-fixture"}`, amount, 40000+i, s.order))
			}
			return write(fmt.Sprintf(`{"data":{"code":101,"ref_id":%d,"message":%q,"card_pan":"sensitive-fixture"},"errors":[]}`, 40000+i, "verified "+gatewayTestMerchant))
		}
	}
	t.Fatalf("unexpected provider request: %s", req.URL)
	return nil, nil
}

func TestGatewayCheckoutRetryCallbackAndDiagnostics(t *testing.T) {
	for _, provider := range []string{"zibal", "zarinpal"} {
		t.Run(provider, func(t *testing.T) {
			h, f, p := placeGatewayFixture(t, provider)
			ctx := context.Background()
			if p.OrderStatus != "placed" || p.PaymentStatus != "pending" || !p.GatewayPayment {
				t.Fatal("order not created pending", p.Status, p.OrderStatus, p.PaymentStatus)
			}
			list, err := h.s.PendingGatewayPayments(ctx, h.buyer)
			if err != nil || len(list) != 1 || list[0].PurchaseID != p.ID || list[0].AttemptID != "" || list[0].ExpiresAt.Sub(p.CreatedAt) != 30*time.Minute {
				t.Fatal("retry list", list, err)
			}
			f.failRequest = true
			key := h.key()
			start, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, key)
			if err != nil || start.RedirectURL != "" || start.AttemptID == "" {
				t.Fatal("failed session still redirected", start, err)
			}
			replay, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, key)
			if err != nil || replay.AttemptID != start.AttemptID || f.requests != 1 {
				t.Fatal("same operation sent a second request", replay, err, f.requests)
			}
			first, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: start.AttemptID}, h.key())
			if err != nil || first.RedirectURL == "" || len(f.sessions) != 1 {
				t.Fatal("retry did not create provider session", first, err)
			}
			if _, err = h.s.CompleteGatewayPayment(ctx, provider, first.AttemptID, "forged-token"); err != backoffice.ErrNotFound {
				t.Fatal("forged token accepted", err)
			}
			checked, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: first.AttemptID, VerifyOnly: true}, h.key())
			if err != nil || checked.PaymentStatus != "failed" || checked.RedirectURL != "" || f.requests != 2 {
				t.Fatal("verifying existing payment must not open another provider session", checked, err, f.requests)
			}
			rows, err := h.s.ReadPurchases(ctx, h.buyer, p.ID)
			if err != nil || rows[0].PaymentStatus != "failed" || rows[0].OrderStatus != "placed" || rows[0].PaymentAttempts[1].Gateway != nil {
				t.Fatal("invalid/cancelled callback altered order or exposed tokens", err)
			}
			failed, err := h.s.ReadOrderPaymentResult(ctx, h.buyer, p.Number, first.AttemptID)
			code := "(کد -51)"
			if provider == "zibal" {
				code = "(وضعیت 3)"
			}
			if err != nil || failed.Status != "failed" || failed.TrackingNumber != "" || !strings.Contains(failed.GatewayMessage, code) {
				t.Fatalf("unexpected failed receipt: %+v, %v", failed, err)
			}
			if _, err := h.s.ReadOrderPaymentResult(ctx, h.other, p.Number, first.AttemptID); err != backoffice.ErrNotFound {
				t.Fatalf("another customer could read the receipt: %v", err)
			}
			next, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: first.AttemptID}, h.key())
			if err != nil || next.AttemptID == first.AttemptID || len(f.sessions) != 2 {
				t.Fatal("replacement session", next, err)
			}
			f.sessions[0].paid = true
			if provider == "zibal" {
				f.sessions[0].mismatch = true
				if _, err = h.s.CompleteGatewayPayment(ctx, provider, first.AttemptID, f.sessions[0].token); err != nil {
					t.Fatal(err)
				}
				w, _ := h.repo.Snapshot(ctx)
				if len(w.Commerce.Entries) != 0 {
					t.Fatal("mismatched provider amount was credited")
				}
				f.sessions[0].mismatch = false
			}
			for range 2 {
				if number, e := h.s.CompleteGatewayPayment(ctx, provider, first.AttemptID, f.sessions[0].token); e != nil || number.OrderNumber != p.Number {
					t.Fatal("verified callback", number, e)
				}
			}
			rows, err = h.s.ReadPurchases(ctx, h.buyer, p.ID)
			if err != nil || rows[0].PaymentStatus != "paid" || rows[0].PaymentStage != "paid" || len(rows[0].PaymentAttempts) != 3 ||
				rows[0].PaymentAttempts[2].FailureCode != "order_paid" || rows[0].PaymentAttempts[1].Status != "paid" || rows[0].PaymentAttempts[0].Status != "gateway-error" {
				t.Fatal("successful older attempt must pay once and close newer session", rows, err)
			}
			w, _ := h.repo.Snapshot(ctx)
			if len(w.Commerce.Entries) != 2 || len(w.Orders) != 1 || w.Orders[0].Payment != "paid" || w.Orders[0].Status != "awaiting-supply" || w.Offers[0].Stock != 4 {
				t.Fatal("settlement ledger or order incorrect")
			}
			list, err = h.s.PendingGatewayPayments(ctx, h.buyer)
			if err != nil || len(list) != 0 {
				t.Fatal("paid order still listed", list, err)
			}
			receipt, err := h.s.ReadOrderPaymentResult(ctx, h.buyer, p.Number, first.AttemptID)
			if err != nil || receipt.Status != "paid" || receipt.TrackingNumber != "40000" || receipt.GatewayMessage != "" {
				t.Fatalf("expected the verified receipt for the older attempt: %+v, %v", receipt, err)
			}
			replaced, err := h.s.ReadOrderPaymentResult(ctx, h.buyer, p.Number, next.AttemptID)
			if err != nil || replaced.Status != "cancelled" || replaced.TrackingNumber != "" {
				t.Fatalf("newer attempt should not inherit the verified receipt: %+v, %v", replaced, err)
			}
			admin, err := h.s.ReadOrderWorkspace(ctx, h.admin, p.ID)
			if err != nil || admin.Purchase.PaymentAttempts[1].Gateway.Reference != "40000" {
				t.Fatal("missing authorized reference", err)
			}
			trace, err := h.s.GatewayDiagnostics(ctx, h.admin, p.ID, first.AttemptID)
			body, _ := json.Marshal(trace)
			if err != nil || len(trace) < 4 || trace[0].Stage != "request" || trace[1].Stage != "redirect" || !strings.Contains(trace[2].Response, "cancelled") ||
				strings.Contains(string(body), "sensitive-fixture") || strings.Contains(string(body), gatewayTestMerchant) {
				t.Fatal("trace missing or contains credentials", err)
			}
			if _, err = h.s.GatewayDiagnostics(ctx, h.ops, p.ID, first.AttemptID); err != backoffice.ErrForbidden {
				t.Fatal("diagnostics accessible to operations", err)
			}
			if _, err = h.s.GatewayDiagnostics(ctx, h.buyer, p.ID, first.AttemptID); err != backoffice.ErrForbidden {
				t.Fatal("diagnostics accessible to customer", err)
			}
		})
	}
}

func TestGatewayLateVerifiedPaymentCreditsWalletOnce(t *testing.T) {
	h, f, p := placeGatewayFixture(t, "zibal")
	ctx := context.Background()
	start, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
	if err != nil || start.RedirectURL == "" {
		t.Fatal(err)
	}
	h.clock.Advance(30 * time.Minute)
	list, err := h.s.PendingGatewayPayments(ctx, h.buyer)
	if err != nil || len(list) > 0 {
		t.Fatal("expired order still retryable", list, err)
	}
	if _, err = h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: start.AttemptID}, h.key()); err != backoffice.ErrInvalidMethod {
		t.Fatal("expired checkout issued a session", err)
	}
	f.sessions[0].paid = true
	for range 2 {
		if _, err = h.s.CompleteGatewayPayment(ctx, "zibal", start.AttemptID, f.sessions[0].token); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	if err != nil || rows[0].Status != "requires-reconfirmation" || rows[0].PaymentStatus == "paid" || rows[0].PaymentAttempts[0].Status != "paid-credit" {
		t.Fatal("late callback revived expired order", rows, err)
	}
	w, _ := h.repo.Snapshot(ctx)
	if len(w.Commerce.Entries) != 1 || w.Commerce.Entries[0].Amount != commerce.Amount(f.sessions[0].amount) || w.Offers[0].Stock != 5 || w.Offers[0].Reserved != 0 {
		t.Fatal("late credit or reservation incorrect")
	}
}

func TestGatewayDuplicateSuccessfulRetryDoesNotCreditTwice(t *testing.T) {
	for _, provider := range []string{"zibal", "zarinpal"} {
		t.Run(provider, func(t *testing.T) {
			h, f, p := placeGatewayFixture(t, provider)
			ctx := context.Background()
			f.failRequest = true
			initial, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
			if err != nil {
				t.Fatal(err)
			}
			first, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: initial.AttemptID}, h.key())
			if err != nil {
				t.Fatal(err)
			}
			second, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: first.AttemptID}, h.key())
			if err != nil {
				t.Fatal(err)
			}
			if len(f.sessions) != 2 {
				t.Fatalf("expected two provider sessions, got %d", len(f.sessions))
			}
			for _, session := range f.sessions {
				session.paid = true
			}
			if _, err = h.s.CompleteGatewayPayment(ctx, provider, first.AttemptID, f.sessions[0].token); err != nil {
				t.Fatal(err)
			}
			if _, err = h.s.CompleteGatewayPayment(ctx, provider, second.AttemptID, f.sessions[1].token); err != nil {
				t.Fatal(err)
			}
			state, err := h.repo.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			credits := 0
			for _, entry := range state.Commerce.Entries {
				if entry.Kind == "gateway-credit" {
					credits++
				}
			}
			if credits != 1 || len(state.Commerce.Entries) != 2 || state.Commerce.Purchases[0].Status != "confirmed" {
				t.Fatalf("duplicate successful callback changed the ledger: credits=%d entries=%d purchase=%s", credits, len(state.Commerce.Entries), state.Commerce.Purchases[0].Status)
			}
			var duplicate *commerce.PaymentAttempt
			for i := range state.Commerce.PaymentAttempts {
				if state.Commerce.PaymentAttempts[i].ID == second.AttemptID {
					duplicate = &state.Commerce.PaymentAttempts[i]
				}
			}
			if duplicate == nil || duplicate.Status != "paid-external-review" || duplicate.FailureCode != "duplicate_gateway_payment" {
				t.Fatalf("duplicate attempt was not held for review: %+v", duplicate)
			}
		})
	}
}

func TestVerifiedGatewayFundsSurviveSalesSuspension(t *testing.T) {
	h, f, p := placeGatewayFixture(t, "zibal")
	ctx := context.Background()
	start, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
	if err != nil || start.RedirectURL == "" {
		t.Fatal(err)
	}
	if err = h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.PurchasePolicy = &commerce.PurchasePolicy{Mode: "closed"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.sessions[0].paid = true
	if _, err = h.s.CompleteGatewayPayment(ctx, "zibal", start.AttemptID, f.sessions[0].token); err != nil {
		t.Fatal(err)
	}
	w, err := h.repo.Snapshot(ctx)
	if err != nil || len(w.Commerce.Entries) != 1 || w.Commerce.PaymentAttempts[0].Status != "paid-credit" ||
		w.Commerce.Purchases[0].Status != "requires-reconfirmation" || w.Offers[0].Reserved != 0 || w.Offers[0].Stock != 5 {
		t.Fatal("suspension lost captured funds or changed stock", err)
	}
}

func TestStandaloneGatewayWalletCharge(t *testing.T) {
	for _, provider := range []string{"zibal", "zarinpal"} {
		t.Run(provider, func(t *testing.T) {
			t.Run("purchase-only", func(t *testing.T) { checkStandaloneGatewayWalletCharge(t, provider, false) })
			t.Run("withdrawable", func(t *testing.T) { checkStandaloneGatewayWalletCharge(t, provider, true) })
		})
	}
}

func checkStandaloneGatewayWalletCharge(t *testing.T, provider string, withdrawable bool) {
	t.Helper()
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	if err := h.s.ConfigureGatewayCallbackBase("http://localhost:5197", true); err != nil {
		t.Fatal(err)
	}
	f := &gatewayFixture{t: t, provider: provider}
	backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: f})
	draft := backoffice.GatewaySettingsInput{Provider: provider, Name: "درگاه آزمون", MinToman: "100", MaxToman: "5000", Active: true, AllCategories: true}
	expectedAmount := int64(12000)
	if provider == "zarinpal" {
		draft.Credentials = map[string]string{"merchant_id": gatewayTestMerchant}
		expectedAmount = 1200
	}
	raw, err := h.s.SaveGatewaySettings(ctx, h.admin, draft, h.key())
	draft = decodeCommerce[backoffice.GatewaySettingsView](t, raw, err).GatewaySettingsInput
	input := backoffice.WalletGatewayStartInput{MethodID: "gateway:" + provider, AmountToman: "۱۲۰۰"}
	if _, err = h.s.StartWalletGatewayPayment(ctx, h.buyer, input, h.key()); err != backoffice.ErrInvalidMethod {
		t.Fatal("disabled gateway wallet switch admitted a payment", err)
	}
	draft.AllowWalletTopup = true
	draft.AllowWalletTopupWithdrawal = withdrawable
	draft.ShippingMethodIDs = []string{"post"}
	raw, err = h.s.SaveGatewaySettings(ctx, h.admin, draft, h.key())
	draft = decodeCommerce[backoffice.GatewaySettingsView](t, raw, err).GatewaySettingsInput
	if draft.AllowWalletTopupWithdrawal != withdrawable {
		t.Fatal("gateway withdrawal setting was not saved")
	}
	view, err := h.s.ReadWallet(ctx, h.buyer)
	if err != nil || len(view.OnlineTopupMethods) != 1 || view.OnlineTopupMethods[0].ID != input.MethodID {
		t.Fatal("wallet offers wrong gateways", err)
	}
	tooLarge := input
	tooLarge.AmountToman = "5001"
	if _, err = h.s.StartWalletGatewayPayment(ctx, h.buyer, tooLarge, h.key()); err != backoffice.ErrInvalidMethod {
		t.Fatal("wallet accepted amount above gateway max", err)
	}
	key := h.key()
	a, err := h.s.StartWalletGatewayPayment(ctx, h.buyer, input, key)
	if err != nil || a.RedirectURL == "" || len(f.sessions) != 1 || f.sessions[0].amount != expectedAmount {
		t.Fatal("toman conversion or wallet redirect", a, err)
	}
	replay, err := h.s.StartWalletGatewayPayment(ctx, h.buyer, input, key)
	if err != nil || replay != a || len(f.sessions) != 1 {
		t.Fatal("wallet start replay created another provider payment", replay, err)
	}
	if _, err = h.s.CompleteGatewayPayment(ctx, provider, a.AttemptID, f.sessions[0].token); err != nil {
		t.Fatal(err)
	}
	if got := h.wallet(t, h.buyer); got.BalanceToman != "0" || got.GatewayTopups[0].Status != "failed" {
		t.Fatal("declined wallet attempt was credited")
	}
	draft.AllowWalletTopupWithdrawal = !withdrawable
	raw, err = h.s.SaveGatewaySettings(ctx, h.admin, draft, h.key())
	decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	f.sessions[0].paid = true
	for i := 0; i < 2; i++ {
		result, e := h.s.CompleteGatewayPayment(ctx, provider, a.AttemptID, f.sessions[0].token)
		if e != nil || result.WalletAttemptID != a.AttemptID || result.OrderNumber != "" {
			t.Fatal("wallet return path or verify", result, e)
		}
	}
	got := h.wallet(t, h.buyer)
	wantWithdrawable := "0"
	if withdrawable {
		wantWithdrawable = "1200"
	}
	if got.BalanceToman != "1200" || got.WithdrawableToman != wantWithdrawable || len(got.Entries) != 1 || got.GatewayTopups[0].Status != "paid" {
		t.Fatal("verified wallet charge did not honor the original setting exactly once", got)
	}
	withdrawal := backoffice.RefundInput{AmountToman: "1200", Instructions: "برداشت آزمایشی"}
	_, err = h.s.RequestRefund(ctx, h.buyer, withdrawal, h.key())
	if withdrawable && err != nil {
		t.Fatal("wallet charge could not be withdrawn", err)
	}
	if !withdrawable && err != backoffice.ErrWithdrawalUnavailable {
		t.Fatal("purchase-only wallet charge was not blocked from withdrawal", err)
	}
	other := h.wallet(t, h.other)
	if other.BalanceToman != "0" || len(other.GatewayTopups) != 0 {
		t.Fatal("another user observed the wallet payment")
	}
	state, _ := h.repo.Snapshot(ctx)
	if len(state.Orders) != 0 || len(state.Commerce.Purchases) != 0 {
		t.Fatal("standalone topup created an order")
	}
}

func TestGatewayShippingRestrictions(t *testing.T) {
	for _, provider := range []string{"zibal", "zarinpal"} {
		t.Run(provider, func(t *testing.T) {
			ctx := context.Background()
			h := newCommerceHarness(t)
			if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
				courier := w.Commerce.Settings.Shipping[0]
				courier.ID = "courier"
				courier.Name = "پیک آزمون"
				w.Commerce.Settings.Shipping = append(w.Commerce.Settings.Shipping, courier)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			f, draft := configureCheckoutGateway(t, h, provider, []string{"courier"})
			saveShipping := func(id string) {
				t.Helper()
				draft.ShippingMethodIDs = []string{id}
				raw, err := h.s.SaveGatewaySettings(ctx, h.admin, draft, h.key())
				draft = decodeCommerce[backoffice.GatewaySettingsView](t, raw, err).GatewaySettingsInput
			}
			h.approve(t, h.deposit(t, h.buyer, "", "card-transfer", "5000", "32345022"))
			h.add(t, h.buyer, "offer1", 1)
			in := h.v2Input(t, h.buyer)
			in.PaymentMethodID = ""
			in.WalletToman = "5000"
			preview, err := h.s.PreviewCheckout(ctx, h.buyer, in)
			if err != nil {
				t.Fatal(err)
			}
			methodID := "gateway:" + provider
			var found bool
			for _, m := range preview.Methods {
				if m.ID == methodID {
					found = true
					if m.Eligible || !strings.Contains(m.Reason, "ارسال") {
						t.Fatal("gateway should be unavailable for post", m)
					}
				}
			}
			if !found {
				t.Fatal("gateway missing from checkout preview")
			}
			in.PaymentMethodID = methodID
			if _, err := h.s.CreateQuote(ctx, h.buyer, in, h.key()); !errors.Is(err, backoffice.ErrInvalidMethod) {
				t.Fatal("gateway accepted an excluded shipment", err)
			}
			in.Shipping["store1"] = "courier"
			q := h.v2Quote(t, h.buyer, in)
			if q.WalletSelectedToman != "5000" || q.PaymentMethod.ID != methodID {
				t.Fatal("eligible gateway could not combine with wallet credit", q)
			}
			p := h.v2Accept(t, h.buyer, q)
			saveShipping("post")
			if list, err := h.s.PendingGatewayPayments(ctx, h.buyer); err != nil || len(list) != 0 {
				t.Fatal("excluded gateway appeared in retry options", list, err)
			}
			if _, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key()); !errors.Is(err, backoffice.ErrInvalidMethod) || len(f.sessions) != 0 {
				t.Fatal("excluded gateway reached the provider", err)
			}
			saveShipping("courier")
			start, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
			if err != nil || start.RedirectURL == "" || len(f.sessions) != 1 {
				t.Fatal("gateway was not started for an allowed shipment", start, err)
			}
			saveShipping("post")
			f.sessions[0].paid = true
			if _, err := h.s.CompleteGatewayPayment(ctx, provider, start.AttemptID, f.sessions[0].token); err != nil {
				t.Fatal(err)
			}
			state, err := h.repo.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			payments, err := h.s.ReadPurchases(ctx, h.buyer, p.ID)
			if err != nil || len(payments) != 1 {
				t.Fatal("could not load the purchase after callback", err)
			}
			var status string
			for _, a := range state.Commerce.PaymentAttempts {
				if a.ID == start.AttemptID {
					status = a.Status
					break
				}
			}
			if len(state.Orders) != 1 || state.Orders[0].Payment != "unpaid" || payments[0].Status != "requires-reconfirmation" || status != "paid-credit" {
				t.Fatalf("gateway credit was not retained for reconfirmation: %d orders, purchase %s, attempt %s", len(state.Orders), payments[0].Status, status)
			}
			if wallet := h.wallet(t, h.buyer); wallet.BalanceToman != q.TotalToman || wallet.HeldToman != "0" {
				t.Fatal("wallet credit or released hold was incorrect", wallet.BalanceToman, wallet.HeldToman)
			}
		})
	}
}

func configureCheckoutGateway(t *testing.T, h *commerceHarness, provider string, shippingIDs []string) (*gatewayFixture, backoffice.GatewaySettingsInput) {
	t.Helper()
	configureGatewayKey(t, h)
	if err := h.s.ConfigureGatewayCallbackBase("http://localhost:5197", true); err != nil {
		t.Fatal(err)
	}
	f := &gatewayFixture{t: t, provider: provider}
	backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: f})
	ctx := context.Background()
	in := backoffice.GatewaySettingsInput{Provider: provider, Name: "درگاه آزمون", MinToman: "0", Active: true, AllCategories: true, ShippingMethodIDs: shippingIDs}
	if provider == "zarinpal" {
		in.Credentials = map[string]string{"merchant_id": gatewayTestMerchant}
	}
	raw, err := h.s.SaveGatewaySettings(ctx, h.admin, in, h.key())
	saved := decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	if !saved.ExecutionReady {
		t.Fatal("saved gateway not ready")
	}
	return f, saved.GatewaySettingsInput
}

func placeGatewayFixture(t *testing.T, provider string) (*commerceHarness, *gatewayFixture, backoffice.PurchaseView) {
	t.Helper()
	h := newCommerceHarness(t)
	f, _ := configureCheckoutGateway(t, h, provider, nil)
	h.add(t, h.buyer, "offer1", 1)
	input := h.v2Input(t, h.buyer)
	input.PaymentMethodID = "gateway:" + provider
	q := h.v2Quote(t, h.buyer, input)
	if q.SalesMethod == nil || q.SalesMethod.ID != "cash" {
		t.Fatal("gateway not associated with cash sale")
	}
	return h, f, h.v2Accept(t, h.buyer, q)
}
