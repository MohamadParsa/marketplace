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
		"/payments/carbon/callback?attempt=wrong&token=fixture&status=success",
		"/payments/carbon/callback?attempt=wrong&token=fixture&status=success&status=cancel",
		"/storefront/payments/carbon/callback?attempt=wrong&token=fixture&status=cancel",
		"/storefront/payments/zibal/callback?attempt=wrong&trackId=1&success=1",
	} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != http.StatusSeeOther || r.Header().Get("Location") != "/cart?payment=pending" || r.Header().Get("Cache-Control") != "no-store" || r.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("invalid correlation should return safely without a customer session", r.Code, r.Header())
		}
	}
	for _, path := range []string{"/payments/retired-provider/callback", "/storefront/payments/retired-provider/callback"} {
		response := httptest.NewRecorder()
		h.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("retired provider still accepts callbacks: %s (%d)", path, response.Code)
		}
	}
}

func TestCashGatewayStartStorageDoesNotRewriteWorkspace(t *testing.T) {
	repo, db := cachePostgres(t)
	ctx := context.Background()
	at := time.Now().UTC()
	const purchase, buyer = "fast-payment-order", "viewer"
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		*w = commerceSeed()
		w.Purchases = append(w.Purchases, backoffice.PurchaseOwner{PurchaseID: purchase, UserID: buyer})
		w.Commerce.Purchases = append(w.Commerce.Purchases, commerce.Purchase{ID: purchase, UserID: buyer, QuoteID: "fast-quote", Status: "awaiting-confirmation", CreatedAt: at})
		w.Commerce.Quotes = append(w.Commerce.Quotes, commerce.Quote{ID: "fast-quote", Status: "reserved", ReservedUntil: at.Add(30 * time.Minute), PaymentMethod: commerce.PaymentMethod{Kind: "online-gateway", GatewayProvider: "zibal"}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var original, updated string
	var originalBytes, updatedBytes int64
	if err := db.QueryRow(ctx, "SELECT s.xmin::text, pg_column_size(v.payload)::bigint FROM review_workspace_storage s JOIN review_workspace v USING(singleton) WHERE s.singleton").Scan(&original, &originalBytes); err != nil {
		t.Fatal(err)
	}
	handled, err := repo.UpdateOrderGateway(ctx, purchase, buyer, func(w *backoffice.Workspace) error {
		if len(w.Products) != 0 || len(w.Commerce.Purchases) != 1 || w.Commerce.Purchases[0].ID != purchase || len(w.Users) != 1 || w.Users[0].ID != buyer {
			t.Fatalf("unexpected or incomplete gateway projection")
		}
		w.Commerce.PaymentAttempts = append(w.Commerce.PaymentAttempts, commerce.PaymentAttempt{ID: "fast-attempt", PurchaseID: purchase, QuoteID: "fast-quote", Status: "pending", Gateway: &commerce.GatewayAttempt{Provider: "zibal"}, CreatedAt: at, UpdatedAt: at})
		w.Commerce.Operations = append(w.Commerce.Operations, commerce.Operation{Scope: "gateway-start:" + buyer, Key: "retry-once", Fingerprint: "test", Result: []byte(`{"attempt_id":"fast-attempt"}`), At: at})
		return nil
	})
	if err != nil || !handled {
		t.Fatal(handled, err)
	}
	handled, err = repo.UpdateOrderGateway(ctx, purchase, buyer, func(w *backoffice.Workspace) error {
		w.Commerce.PaymentAttempts[0].Gateway.RequestFinished = true
		return nil
	})
	if err != nil || !handled {
		t.Fatal(handled, err)
	}
	if err := db.QueryRow(ctx, "SELECT s.xmin::text, pg_column_size(v.payload)::bigint FROM review_workspace_storage s JOIN review_workspace v USING(singleton) WHERE s.singleton").Scan(&updated, &updatedBytes); err != nil {
		t.Fatal(err)
	}
	if original != updated || originalBytes != updatedBytes {
		t.Fatalf("payment start rewrote workspace: %s/%d to %s/%d", original, originalBytes, updated, updatedBytes)
	}
	if err := repo.RecordGatewayStartFailure(ctx, purchase, "unrelated", backoffice.GatewayStartFailure{At: at, Stage: "save-attempt", Code: "test-failure"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordGatewayStartFailure(ctx, purchase, buyer, backoffice.GatewayStartFailure{At: at, Stage: "save-attempt", Code: "test-failure", RequestID: "fixture-request"}); err != nil {
		t.Fatal(err)
	}
	flow, err := repo.GatewayStartFailures(ctx, purchase)
	if err != nil || len(flow) != 1 || flow[0].RequestID != "fixture-request" {
		t.Fatal(flow, err)
	}
	if err = repo.Update(ctx, func(w *backoffice.Workspace) error {
		if len(w.Commerce.PaymentAttempts) != 1 || !w.Commerce.PaymentAttempts[0].Gateway.RequestFinished {
			t.Fatal("general repository did not see gateway attempt")
		}
		w.Commerce.PaymentAttempts[0].Status = "failed"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w, err := repo.Snapshot(ctx)
	if err != nil || len(w.Commerce.PaymentAttempts) != 1 || w.Commerce.PaymentAttempts[0].Status != "failed" || len(w.Commerce.Operations) != 1 {
		t.Fatal("gateway history not preserved through generic update", err)
	}
	t.Logf("workspace tuple unchanged at %d bytes during gateway start/response writes", originalBytes)
}
