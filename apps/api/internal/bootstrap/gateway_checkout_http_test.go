package bootstrap_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestGatewayWalletEntriesPersistInPostgres(t *testing.T) {
	repo, db := cachePostgres(t)
	ctx := context.Background()
	at := time.Now().UTC()
	err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		*w = commerceSeed()
		if w.Commerce == nil {
			w.Commerce = &commerce.State{Settings: commerce.DefaultSettings()}
		}
		w.Commerce.Entries = append(w.Commerce.Entries,
			commerce.WalletEntry{ID: "gateway-credit-fixture", UserID: "viewer", Source: "gateway:fixture", Kind: "gateway-credit", Amount: 15000, At: at},
			commerce.WalletEntry{ID: "gateway-debit-fixture", UserID: "viewer", Source: "order:fixture", Kind: "order-payment", Amount: -15000, At: at},
		)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var count int
	var balance int64
	if err = db.QueryRow(ctx, "SELECT COUNT(*), SUM(amount) FROM commerce_wallet_entries WHERE user_id='viewer'").Scan(&count, &balance); err != nil || count != 2 || balance != 0 {
		t.Fatal("gateway credit and order debit did not persist", count, balance, err)
	}
	_, err = db.Exec(ctx, "INSERT INTO commerce_wallet_entries (id,user_id,source,amount,kind,created_at,fingerprint) VALUES ('invalid-credit','viewer','invalid-source',-15000,'gateway-credit',now(),'fixture')")
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
		t.Fatal("the ledger accepted a negative gateway credit", err)
	}
}

func TestGatewayCheckoutHTTPRoutesAndCustomerOwnership(t *testing.T) {
	cfg := gatewaySettingsConfig()
	cfg.PaymentPublicBaseURL = "http://localhost:5197"
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, backofficememory.New(commerceSeed()))
	admin := login(t, h, "09000000001")
	buyer := loginAt(t, h, "storefront", "09000000005")["token"].(string)
	g := backoffice.GatewaySettingsInput{Provider: "zibal", Name: "زیبال آزمایشی", MinToman: "0", Active: true, AllCategories: true}
	commerceHTTP(t, h, admin, "", "POST", "/backoffice/commerce/gateways", g, "activate-fixture", 200)
	cart := readJSON[backoffice.CartView](t, commerceHTTP(t, h, buyer, "", "GET", "/storefront/cart", nil, "", 200))
	cart = readJSON[backoffice.CartView](t, commerceHTTP(t, h, buyer, "", "POST", "/storefront/cart", backoffice.CartMutation{Action: "add", OfferID: "offer", Quantity: 1, Version: cart.Version}, "fixture-add", 200))
	addr := readJSON[commerce.Address](t, commerceHTTP(t, h, buyer, "", "POST", "/storefront/account/addresses", backoffice.AddressInput{Recipient: "گیرنده ساختگی", RecipientSelf: new(bool), RecipientNationalID: "0013547895", Phone: "09000000111", Province: "تهران", City: "تهران", Street: "نشانی ساختگی آزمون", PostalCode: "1234567890", HouseNumber: "12"}, "fixture-address", 200))
	input := backoffice.QuoteInput{ContractVersion: 2, CartVersion: cart.Version, AddressID: addr.ID, Shipping: map[string]string{"s1": "post"}, WalletToman: "0", PaymentMethodID: "gateway:zibal"}
	q := readJSON[backoffice.QuoteView](t, commerceHTTP(t, h, buyer, "", "POST", "/storefront/checkout/quotes", input, "fixture-quote", 200))
	p := readJSON[backoffice.PurchaseView](t, commerceHTTP(t, h, buyer, "", "POST", "/storefront/checkout/purchases", backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman, TermsDigest: q.TermsDigest}, "fixture-place", 200))
	rows := readJSON[[]backoffice.PendingGatewayPayment](t, commerceHTTP(t, h, buyer, "", "GET", "/storefront/checkout/pending-payments", nil, "", 200))
	if len(rows) != 1 || rows[0].PurchaseID != p.ID || p.Status != "awaiting-confirmation" {
		t.Fatal("pending order was not exposed to its buyer")
	}
	commerceHTTP(t, h, "", "", "GET", "/storefront/checkout/pending-payments", nil, "", 401)
	for _, site := range []string{"cross-site", "same-origin"} {
		r := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:5197/storefront/payments/session", nil)
		req.Header.Set("Sec-Fetch-Site", site)
		req.AddCookie(&http.Cookie{Name: "cherriva-payment-return", Value: buyer})
		h.ServeHTTP(r, req)
		if site == "cross-site" {
			if r.Code != http.StatusForbidden {
				t.Fatal("cross-origin session recovery allowed", r.Code)
			}
			continue
		}
		cookies := r.Result().Cookies()
		if r.Code != http.StatusOK || len(cookies) != 1 || cookies[0].MaxAge >= 0 || cookies[0].Path != req.URL.Path ||
			r.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("payment session recovery did not consume cookie or was cacheable", r.Code, r.Header())
		}
	}
	commerceHTTP(t, h, buyer, "", "POST", "/storefront/checkout/purchases/order-of-another-buyer/gateway-payment", backoffice.GatewayStartInput{}, "fixture-mismatch", 404)
	commerceHTTP(t, h, buyer, "", "GET", "/backoffice/commerce/orders/"+p.ID+"/gateway-attempts/fake", nil, "", 401)
	for _, path := range []string{
		"/payments/zibal/callback?attempt=wrong&trackId=1&success=1",
		"/payments/zarinpal/callback?attempt=wrong&Authority=none&Status=OK",
		"/storefront/payments/zibal/callback?attempt=wrong&trackId=1&success=1",
		"/storefront/payments/zarinpal/callback?attempt=wrong&Authority=none&Status=OK",
	} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != http.StatusSeeOther || r.Header().Get("Location") != "/cart?payment=pending" || r.Header().Get("Cache-Control") != "no-store" || r.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("invalid correlation should return safely without a customer session", r.Code, r.Header())
		}
	}
}
