package bootstrap_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestStorePaymentPermissionsPostgres(t *testing.T) {
	repo, pool := cachePostgres(t)
	ctx := context.Background()
	seed := commerceSeed()
	other := seed.Offers[0]
	other.ID, other.StoreID = "other-offer", "s2"
	seed.Offers = append(seed.Offers, other)
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error { *w = seed; return nil }); err != nil {
		t.Fatal(err)
	}
	size := func() int64 {
		var n int64
		if err := pool.QueryRow(ctx, "SELECT pg_total_relation_size('review_workspace_storage')").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := size()
	cfg := gatewaySettingsConfig()
	cfg.PaymentPublicBaseURL = "https://store.example"
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	admin := login(t, h, "09000000001")
	buyer := loginAt(t, h, "storefront", "09000000005")["token"].(string)
	seller := loginAt(t, h, "seller", "09120000012")["token"].(string)
	api := func(token, method, path string, body any, key string, status int) []byte {
		t.Helper()
		return commerceHTTP(t, h, token, "", method, path, body, key, status)
	}
	config := backoffice.GatewaySettingsInput{Provider: "torobpay", Name: "ترب‌پی", Active: true, MinToman: "20000",
		AllCategories: true, Values: map[string]string{"environment": "production"},
		Credentials: map[string]string{"client_id": "test-client", "client_secret": "fixture-secret", "username": "fixture-user", "api_password": "fixture-password"}}
	api(admin, http.MethodPost, "/backoffice/commerce/gateways", config, "store-payments-torob", 200)

	const adminPath = "/backoffice/stores/s1/payment-methods"
	const sellerPath = "/seller/stores/s1/payment-methods"
	const torob = "gateway:torobpay"
	method := func(data backoffice.StorePaymentView, id string) (backoffice.StorePaymentChoice, bool) {
		i := slices.IndexFunc(data.Choices, func(m backoffice.StorePaymentChoice) bool { return m.ID == id })
		if i >= 0 {
			return data.Choices[i], true
		}
		return backoffice.StorePaymentChoice{}, false
	}
	managed := readJSON[[]backoffice.StorePaymentDirectoryRow](t, api(seller, http.MethodGet, "/seller/stores/payment-methods", nil, "", 200))
	if len(managed) != 1 || managed[0].ID != "s1" {
		t.Fatal("seller store directory escaped membership", managed)
	}
	initial := readJSON[backoffice.StorePaymentView](t, api(admin, http.MethodGet, adminPath, nil, "", 200))
	if opt, found := method(initial, torob); !found || !opt.Granted || !opt.Enabled || !opt.Active {
		t.Fatal("an existing store did not inherit the active gateway", opt)
	}
	set := func(token, path string, body any, key string) backoffice.StorePaymentView {
		return readJSON[backoffice.StorePaymentView](t, api(token, http.MethodPost, path, body, key, 200))
	}
	adminRule := map[string]any{"version": initial.Version, "selected_only": true, "allowed_ids": []string{torob}}
	api(seller, http.MethodPost, sellerPath, adminRule, "seller-grant-denied", 400)
	api(seller, http.MethodGet, "/seller/stores/s2/payment-methods", nil, "", 403)
	api(buyer, http.MethodGet, adminPath, nil, "", 401)
	granted := set(admin, adminPath, adminRule, "admin-grant")
	sellerView := readJSON[backoffice.StorePaymentView](t, api(seller, http.MethodGet, sellerPath, nil, "", 200))
	if len(sellerView.Choices) != 1 || sellerView.Choices[0].ID != torob {
		t.Fatal("seller saw options outside the grant", sellerView.Choices)
	}
	api(seller, http.MethodPost, sellerPath, map[string]any{"version": granted.Version, "disabled_ids": []string{"card-transfer"}}, "bad-toggle", 400)
	off := set(seller, sellerPath, map[string]any{"version": granted.Version, "disabled_ids": []string{torob}}, "seller-off")
	api(admin, http.MethodPost, adminPath, map[string]any{"version": granted.Version, "selected_only": false}, "stale-admin", 409)

	cart := readJSON[backoffice.CartView](t, api(buyer, http.MethodGet, "/storefront/cart", nil, "", 200))
	for i, offer := range []string{"offer", "other-offer"} {
		cart = readJSON[backoffice.CartView](t, api(buyer, http.MethodPost, "/storefront/cart", backoffice.CartMutation{
			Action: "add", OfferID: offer, Quantity: 1, Version: cart.Version,
		}, fmt.Sprintf("add-%d", i), 200))
	}
	addr := readJSON[commerce.Address](t, api(buyer, http.MethodPost, "/storefront/account/addresses", backoffice.AddressInput{
		Recipient: "گیرنده ساختگی", RecipientSelf: new(bool), RecipientNationalID: "0013547895",
		Phone: "09000000111", Province: "تهران", City: "تهران", Street: "نشانی نمونه", PostalCode: "1234567890", HouseNumber: "12",
	}, "payment-policy-address", 200))
	in := backoffice.QuoteInput{ContractVersion: 2, CartVersion: cart.Version, AddressID: addr.ID,
		Shipping: map[string]string{"s1": "post", "s2": "post"}, WalletToman: "0"}
	preview := func(want bool) {
		t.Helper()
		v := readJSON[backoffice.CheckoutPreview](t, api(buyer, http.MethodPost, "/storefront/checkout/preview", in, "", 200))
		i := slices.IndexFunc(v.Methods, func(m backoffice.MethodEligibility) bool { return m.ID == torob })
		if i < 0 || v.Methods[i].Eligible != want || (!want && !strings.Contains(v.Methods[i].Reason, "فروشگاه")) {
			t.Fatalf("unexpected TorobPay in mixed cart: want eligible=%t", want)
		}
	}
	preview(false)
	selected := in
	selected.PaymentMethodID = torob
	api(buyer, http.MethodPost, "/storefront/checkout/quotes", selected, "policy-blocked-quote", 400)
	on := set(seller, sellerPath, map[string]any{"version": off.Version, "disabled_ids": []string{}}, "seller-on")
	preview(true)
	q := readJSON[backoffice.QuoteView](t, api(buyer, http.MethodPost, "/storefront/checkout/quotes", selected, "policy-quote", 200))
	order := readJSON[backoffice.PurchaseView](t, api(buyer, http.MethodPost, "/storefront/checkout/purchases",
		backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman, TermsDigest: q.TermsDigest}, "policy-order", 200))
	set(admin, adminPath, map[string]any{"version": on.Version, "selected_only": true, "allowed_ids": []string{"card-transfer"}}, "admin-withdraw")
	api(buyer, http.MethodPost, "/storefront/checkout/purchases/"+order.ID+"/gateway-payment", backoffice.GatewayStartInput{}, "policy-blocked-attempt", 400)
	t.Logf("workspace storage on test dataset: before=%d bytes after=%d bytes", before, size())
}
