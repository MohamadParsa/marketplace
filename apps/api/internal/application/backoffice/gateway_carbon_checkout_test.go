package backoffice_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func carbonOrder(t *testing.T, h *commerceHarness, host string) backoffice.PurchaseView {
	t.Helper()
	configureGatewayKey(t, h)
	if err := h.s.ConfigureGatewayCallbackBase("https://store.example", false); err != nil {
		t.Fatal(err)
	}
	in := backoffice.GatewaySettingsInput{Provider: "carbon", Name: "کربن", Active: true, MinToman: "0", AllCategories: true,
		Values: map[string]string{"redirect_host": host}, Credentials: map[string]string{"merchant_id": gatewayTestMerchant}}
	raw, err := h.s.SaveGatewaySettings(context.Background(), h.admin, in, h.key())
	saved := decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	if !saved.ExecutionReady || strings.Contains(string(raw), gatewayTestMerchant) {
		t.Fatal("Carbon credentials leaked or gateway is unavailable")
	}
	h.add(t, h.buyer, "offer1", 2)
	qin := h.v2Input(t, h.buyer)
	qin.PaymentMethodID = "gateway:carbon"
	q := h.v2Quote(t, h.buyer, qin)
	return h.v2Accept(t, h.buyer, q)
}

func TestCarbonGatewayVerifyAndLedger(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	purchase := carbonOrder(t, h, "pay.carbon.ir")
	const token = "fixture-carbon-session-token"
	const redirect = "https://pay.carbon.ir/session/" + token
	var invoiceRef string
	var amount int64
	var requested, verified atomic.Int32
	var verifyMode atomic.Int32
	backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: liveGatewayTransport(func(r *http.Request) (*http.Response, error) {
		var in struct {
			Merchant    string `json:"merchant_code"`
			Token       string `json:"token"`
			Callback    string `json:"callback_url"`
			Reference   string `json:"invoice_reference"`
			Amount      int64  `json:"invoice_amount"`
			InvoiceDate string `json:"invoice_date"`
			Mobile      string `json:"payer_mobile"`
			Items       []struct {
				Quantity int64  `json:"quantity"`
				Price    string `json:"unit_price"`
				Discount string `json:"unit_discount"`
				Tax      string `json:"unit_tax_amount"`
			} `json:"items"`
		}
		if r.Method != "POST" || r.URL.Host != "api.carbon.ir" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Merchant != gatewayTestMerchant {
			t.Error("unexpected Carbon request")
		}
		switch r.URL.Path {
		case "/v1/cpg/payments":
			requested.Add(1)
			invoiceRef, amount = in.Reference, in.Amount
			callback, err := url.Parse(in.Callback)
			if err != nil || callback.Host != "store.example" || callback.Path != "/payments/carbon/callback" || callback.Query().Get("attempt") == "" ||
				len(invoiceRef) != 40 || in.InvoiceDate == "" || in.Mobile != "" {
				t.Error("wrong Carbon invoice envelope")
			}
			var total int64
			for _, item := range in.Items {
				price, e1 := strconv.ParseInt(item.Price, 10, 64)
				discount, e2 := strconv.ParseInt(item.Discount, 10, 64)
				if e1 != nil || e2 != nil || item.Tax != "0" {
					t.Error("wrong item money encoding")
				}
				total += item.Quantity * (price - discount)
			}
			if amount <= 0 || total != amount {
				t.Errorf("payment %d does not equal invoice sum %d", amount, total)
			}
			return paymentReply(http.StatusCreated, fmt.Sprintf(`{"data":{"token":%q,"redirect_url":%q}}`, token, redirect)), nil
		case "/v1/cpg/payments/verify":
			verified.Add(1)
			if in.Reference != invoiceRef || in.Amount != amount || in.Token != token {
				t.Error("verify did not use the stored invoice and token")
			}
			switch verifyMode.Load() {
			case 0:
				return paymentReply(http.StatusOK, fmt.Sprintf(`{"data":{"token":%q,"invoice_amount":%d,"is_paid":false}}`, token, amount)), nil
			case 1:
				return paymentReply(http.StatusOK, fmt.Sprintf(`{"data":{"token":%q,"invoice_amount":%d,"is_paid":true}}`, token, amount+1)), nil
			case 2:
				return paymentReply(http.StatusOK, fmt.Sprintf(`{"data":{"token":"foreign","invoice_amount":%d,"is_paid":true}}`, amount)), nil
			case 3:
				return nil, context.DeadlineExceeded
			default:
				return paymentReply(http.StatusOK, fmt.Sprintf(`{"data":{"token":%q,"invoice_amount":%d,"is_paid":true}}`, token, amount)), nil
			}
		default:
			t.Error("unknown provider endpoint")
			return paymentReply(404, `{}`), nil
		}
	})})
	start, err := h.s.StartGatewayPayment(ctx, h.buyer, purchase.ID, backoffice.GatewayStartInput{}, h.key())
	if err != nil || start.RedirectURL != redirect {
		t.Fatalf("open Carbon: %+v %v", start, err)
	}
	if _, err = h.s.RecordCarbonCallback(ctx, start.AttemptID, "forged", "success", "store.example"); err != backoffice.ErrNotFound {
		t.Fatal("forged token", err)
	}
	if _, err = h.s.RecordCarbonCallback(ctx, start.AttemptID, token, "success", "other.example"); err != backoffice.ErrNotFound {
		t.Fatal("untrusted callback host", err)
	}
	cancel, err := h.s.RecordCarbonCallback(ctx, start.AttemptID, token, "cancel", "store.example")
	if err != nil || cancel.Outcome != "failed" || verified.Load() != 0 {
		t.Fatal("cancelled callback reached provider", cancel, err)
	}
	retry, err := h.s.StartGatewayPayment(ctx, h.buyer, purchase.ID, backoffice.GatewayStartInput{AttemptID: start.AttemptID}, h.key())
	if err != nil || retry.RedirectURL != redirect || requested.Load() != 1 {
		t.Fatal("second payment session was created", retry, err)
	}
	for i := int32(0); i < 4; i++ {
		verifyMode.Store(i)
		result, err := h.s.RecordCarbonCallback(ctx, start.AttemptID, token, "success", "store.example")
		if err != nil || result.Outcome == "paid" {
			t.Fatal("unconfirmed payment was accepted", result, err)
		}
	}
	verifyMode.Store(4)
	var callbacks sync.WaitGroup
	for range 4 {
		callbacks.Add(1)
		go func() {
			defer callbacks.Done()
			if _, err := h.s.RecordCarbonCallback(ctx, start.AttemptID, token, "success", "store.example"); err != nil {
				t.Error(err)
			}
		}()
	}
	callbacks.Wait()
	receipt, err := h.s.ReadOrderPaymentResult(ctx, h.buyer, purchase.Number, start.AttemptID)
	if err != nil || receipt.Status != "paid" || !receipt.InternalReference || receipt.TrackingNumber != invoiceRef || verified.Load() != 5 {
		t.Fatal("invalid final receipt or repeated verification", receipt, err, verified.Load())
	}
	w, err := h.repo.Snapshot(ctx)
	if err != nil || len(w.Commerce.Entries) != 0 || len(w.FinanceOperations) != 1 || w.FinanceOperations[0].PaymentAttemptID != start.AttemptID || w.Orders[0].Payment != "paid" {
		t.Fatal("expected one financial payment and one paid order", err)
	}
	calls, err := h.s.GatewayDiagnostics(ctx, h.admin, purchase.ID, start.AttemptID)
	data, _ := json.Marshal(calls)
	if err != nil || len(calls) < 2 || strings.Contains(string(data), token) || strings.Contains(string(data), gatewayTestMerchant) {
		t.Fatal("diagnostics leak or missing diagnostics", err)
	}
}

func TestCarbonLatePaymentNeedsReviewWithoutWalletCredit(t *testing.T) {
	h := newCommerceHarness(t)
	p := carbonOrder(t, h, "pay.carbon.ir")
	const providerToken = "late-carbon-fixture"
	var amount int64
	backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: liveGatewayTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/cpg/payments" {
			var invoice struct {
				Amount int64 `json:"invoice_amount"`
			}
			if e := json.NewDecoder(r.Body).Decode(&invoice); e != nil {
				return nil, e
			}
			amount = invoice.Amount
			return paymentReply(201, `{"data":{"token":"late-carbon-fixture","redirect_url":"https://pay.carbon.ir/fixture"}}`), nil
		}
		return paymentReply(200, fmt.Sprintf(`{"data":{"token":%q,"invoice_amount":%d,"is_paid":true}}`, providerToken, amount)), nil
	})})
	ctx := context.Background()
	start, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
	if err != nil || start.RedirectURL == "" {
		t.Fatal(start, err)
	}
	h.clock.Advance(31 * time.Minute)
	for range 2 {
		result, err := h.s.RecordCarbonCallback(ctx, start.AttemptID, providerToken, "success", "store.example")
		if err != nil || result.Outcome != "paid-external-review" {
			t.Fatal(result, err)
		}
	}
	w, err := h.repo.Snapshot(ctx)
	if err != nil || len(w.Commerce.Entries) != 0 || len(w.FinanceOperations) != 1 || w.Orders[0].Payment == "paid" {
		t.Fatal("late prepaid order was revived or wallet credited", err)
	}
}

func TestCarbonPaymentRequestUncertainOrDeclined(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		body         string
		wantRequests int32
	}{
		{"timeout", 0, "", 1},
		{"provider outage", 503, `{"type":"server_error"}`, 1},
		{"unsafe redirect", 201, `{"data":{"token":"fixture","redirect_url":"https://pay.carbon.ir.attacker.invalid/token"}}`, 1},
		{"merchant rejected", 422, `{"type":"merchant_code_error"}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCommerceHarness(t)
			p := carbonOrder(t, h, "pay.carbon.ir")
			var requests atomic.Int32
			backoffice.SetGatewayHTTPForTest(h.s, &http.Client{Transport: liveGatewayTransport(func(*http.Request) (*http.Response, error) {
				requests.Add(1)
				if tc.status == 0 {
					return nil, context.DeadlineExceeded
				}
				return paymentReply(tc.status, tc.body), nil
			})})
			ctx := context.Background()
			first, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{}, h.key())
			if err != nil || first.RedirectURL != "" || first.PaymentStatus != "gateway-error" {
				t.Fatal(first, err)
			}
			next, err := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: first.AttemptID}, h.key())
			if err != nil || next.RedirectURL != "" || requests.Load() != tc.wantRequests {
				t.Fatal(next, err, requests.Load())
			}
			if tc.status == 422 && !strings.Contains(first.ErrorMessage, "کد پذیرنده") {
				t.Fatal("missing translated merchant error")
			}
		})
	}
}
