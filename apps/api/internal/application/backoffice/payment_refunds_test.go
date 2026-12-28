package backoffice_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestPaymentRefundMixedWalletAndGatewayKeepsBothOrigins(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	provider, settings := configureCheckoutGateway(t, h, "zibal", nil)
	markup := 250
	settings.MarkupBPS = &markup
	settings.RefundWalletWithdrawable = true
	raw, err := h.s.SaveGatewaySettings(ctx, h.admin, settings, h.key())
	decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	h.credit(t, "20000", false)
	h.add(t, h.buyer, "offer1", 1)
	in := h.v2Input(t, h.buyer)
	in.PaymentMethodID = "gateway:zibal"
	in.WalletToman = "20000"
	q := h.v2Quote(t, h.buyer, in)
	p := h.v2Accept(t, h.buyer, q)
	preview, err := h.s.ReadPaymentRefund(ctx, h.admin, p.ID)
	if err != nil || preview.Reason == "" {
		t.Fatalf("unpaid purchase refundable: %+v %v", preview, err)
	}
	start, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
	if err != nil || len(provider.sessions) != 1 {
		t.Fatalf("gateway start: %+v %v", start, err)
	}
	provider.sessions[0].paid = true
	if _, err = h.s.CompleteGatewayPayment(ctx, "zibal", start.AttemptID, provider.sessions[0].token); err != nil {
		t.Fatal(err)
	}
	if _, err = h.s.ReadPaymentRefund(ctx, h.buyer, p.ID); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("customer read the admin operation: %v", err)
	}
	preview, err = h.s.ReadPaymentRefund(ctx, h.admin, p.ID)
	if err != nil || preview.Reason != "" || preview.RefundableToman != "122500" || preview.WalletToman != "20000" || preview.GatewayToWalletToman != "102500" || preview.OnlineAvailable || !preview.RefundWalletWithdrawable {
		t.Fatalf("incorrect source split: %+v %v", preview, err)
	}
	request := backoffice.PaymentRefundInput{Version: preview.Version, Method: "online", Reason: "بازگشت آزمایشی", AmountToman: preview.RefundableToman}
	if _, err = h.s.StartPaymentRefund(ctx, h.admin, p.ID, request, h.key()); !errors.Is(err, backoffice.ErrInvalidMethod) {
		t.Fatalf("unconfigured online refund supported: %v", err)
	}
	request.Method = "wallet"
	key := h.key()
	var results [2]backoffice.PaymentRefundView
	var errs [2]error
	var group sync.WaitGroup
	for i := range results {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			results[i], errs[i] = h.s.StartPaymentRefund(ctx, h.admin, p.ID, request, key)
		}(i)
	}
	group.Wait()
	if errs[0] != nil || errs[1] != nil || results[0] != results[1] || results[0].Status != "completed" {
		t.Fatalf("wallet refund replay: %+v %v", results, errs)
	}
	if _, err = h.s.StartPaymentRefund(ctx, h.admin, p.ID, request, h.key()); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("allowed a duplicate refund: %v", err)
	}
	wallet := h.wallet(t, h.buyer)
	if wallet.BalanceToman != "122500" || wallet.WithdrawableToman != "102500" || wallet.PurchaseOnlyToman != "20000" {
		t.Fatalf("restrictions not preserved: %s %s %s", wallet.BalanceToman, wallet.WithdrawableToman, wallet.PurchaseOnlyToman)
	}
	var sources int
	for _, entry := range wallet.Entries {
		if entry.RefundOrigin == nil {
			continue
		}
		sources++
		if entry.RefundOrigin.PurchaseID != p.ID || entry.RefundOrigin.OrderNumber == 0 || entry.RefundOrigin.PaymentAttemptID != "" || entry.Withdrawable == nil {
			t.Fatalf("unsafe or incomplete source: %+v", entry)
		}
		if entry.Kind == "order-gateway-refund-credit" && (entry.RefundOrigin.GatewayProvider != "zibal" || !*entry.Withdrawable) {
			t.Fatalf("gateway source not visible: %+v", entry)
		}
	}
	if sources != 2 {
		t.Fatalf("expected two wallet movements, found %d", sources)
	}
	orders, err := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	if err != nil || len(orders) != 1 {
		t.Fatalf("purchase view: %v", err)
	}
	history := orders[0].PaymentRefunds
	if len(history) != 1 || history[0] != results[0] {
		t.Fatalf("customer history: %+v %v", history, err)
	}
	if _, err = h.s.ReadPurchases(ctx, h.other, p.ID); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("unrelated buyer read refund history: %v", err)
	}
	state, err := h.repo.Snapshot(ctx)
	if err != nil || len(state.Commerce.OrderRefunds) != 1 || state.Commerce.OrderRefunds[0].GatewayMarkup != commerce.Amount(25000) ||
		len(state.Commerce.OrderRefunds[0].Adjustments) != 2 {
		t.Fatalf("finance adjustment not recorded once: %+v %v", state.Commerce.OrderRefunds, err)
	}
}

func TestPaymentRefundWorkerPostsWalletAfterOnlineResultOnce(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	provider, _ := configureCheckoutGateway(t, h, "zibal", nil)
	h.credit(t, "20000", false)
	h.add(t, h.buyer, "offer1", 1)
	in := h.v2Input(t, h.buyer)
	in.PaymentMethodID = "gateway:zibal"
	in.WalletToman = "20000"
	p := h.v2Accept(t, h.buyer, h.v2Quote(t, h.buyer, in))
	start, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
	if err != nil || len(provider.sessions) != 1 {
		t.Fatalf("fixture start: %v", err)
	}
	provider.sessions[0].paid = true
	if _, err = h.s.CompleteGatewayPayment(ctx, "zibal", start.AttemptID, provider.sessions[0].token); err != nil {
		t.Fatal(err)
	}

	// The production credit gateway currently requires full external payment.
	// Use a synthetic mixed receipt to exercise pending online-plus-wallet settlement.
	draft := backoffice.GatewaySettingsInput{Provider: "digipay", Name: "دیجی‌پی", MinToman: "0", OnlineRefundEnabled: true, AllCategories: true,
		Values:      map[string]string{"environment": "local-live", "plan_loan": "true"},
		Credentials: map[string]string{"client_id": "test-id", "client_secret": "test-secret", "username": "fixture", "api_password": "test-password"},
	}
	raw, err := h.s.SaveGatewaySettings(ctx, h.admin, draft, h.key())
	settings := decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	if err = h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		var connection commerce.GatewaySettings
		for _, g := range w.Commerce.GatewaySettings {
			if g.ID == settings.ID {
				connection = g
				break
			}
		}
		for i := range w.Commerce.PaymentAttempts {
			a := &w.Commerce.PaymentAttempts[i]
			if a.ID == start.AttemptID {
				a.MethodName = "دیجی‌پی"
				a.Gateway.Provider, a.Gateway.Plan, a.Gateway.TrackingCode, a.Gateway.Connection = "digipay", "loan", "test-sale-reference", connection
				return nil
			}
		}
		return backoffice.ErrNotFound
	}); err != nil {
		t.Fatal(err)
	}
	mock := &mixedRefundTransport{}
	backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: mock})
	preview, err := h.s.ReadPaymentRefund(ctx, h.admin, p.ID)
	if err != nil || !preview.OnlineAvailable || preview.OnlineToman != "100000" || preview.WalletToman != "20000" {
		t.Fatalf("mixed preview: %+v %v", preview, err)
	}
	input := backoffice.PaymentRefundInput{Version: preview.Version, Method: "online", Reason: "بازگشت آزمایشی", AmountToman: preview.RefundableToman, OnlineToman: preview.OnlineToman}
	refund, err := h.s.StartPaymentRefund(ctx, h.admin, p.ID, input, h.key())
	if err != nil || refund.Status != "pending" || mock.posts != 1 || h.wallet(t, h.buyer).BalanceToman != "0" {
		t.Fatalf("posted money early or wrong status: %+v, %v", refund, err)
	}
	if _, err = h.s.StartPaymentRefund(ctx, h.admin, p.ID, input, h.key()); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("duplicate refund during provider inquiry: %v", err)
	}
	mock.completed = true
	if _, err = h.s.RunPaymentRefundInquiry(ctx, ""); err != nil {
		t.Fatal(err)
	}
	state, err := h.s.CheckPaymentRefund(ctx, h.admin, p.ID, refund.ID)
	if err != nil || state.Status != "completed" || mock.posts != 1 {
		t.Fatalf("worker did not finalize: %+v %v", state, err)
	}
	if _, err = h.s.RunPaymentRefundInquiry(ctx, ""); err != nil {
		t.Fatal(err)
	}
	wallet := h.wallet(t, h.buyer)
	if wallet.BalanceToman != "20000" || wallet.WithdrawableToman != "0" {
		t.Fatal("wrong wallet refund", wallet.BalanceToman, wallet.WithdrawableToman)
	}
}

type mixedRefundTransport struct {
	posts      int
	completed  bool
	providerID string
}

func (m *mixedRefundTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp := httptest.NewRecorder()
	switch {
	case strings.HasSuffix(req.URL.Path, "/oauth/token"):
		fmt.Fprint(resp, `{"access_token":"synthetic"}`)
	case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/refunds"):
		m.posts++
		var data struct{ ProviderID string }
		if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
			return nil, err
		}
		m.providerID = data.ProviderID
		fmt.Fprint(resp, `{"trackingCode":"provider-refund"}`)
	case req.Method == http.MethodGet && m.providerID != "" && strings.HasSuffix(req.URL.Path, "/"+m.providerID):
		status := 2
		if m.completed {
			status = 0
		}
		fmt.Fprintf(resp, `{"providerId":%q,"trackingCode":"provider-refund","status":%d,"result":{"status":0}}`, m.providerID, status)
	default:
		return nil, errors.New("unexpected fixture request")
	}
	return resp.Result(), nil
}
