package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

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
	commerceHTTP(t, h, buyer, "", "POST", "/storefront/checkout/purchases/order-of-another-buyer/gateway-payment", backoffice.GatewayStartInput{}, "fixture-mismatch", 404)
	commerceHTTP(t, h, buyer, "", "GET", "/backoffice/commerce/orders/"+p.ID+"/gateway-attempts/fake", nil, "", 401)
	for _, path := range []string{"/storefront/payments/zibal/callback?attempt=wrong&trackId=1&success=1", "/storefront/payments/zarinpal/callback?attempt=wrong&Authority=none&Status=OK"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != http.StatusSeeOther || r.Header().Get("Location") != "/cart?payment=pending" || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("invalid correlation should return safely without a customer session", r.Code, r.Header())
		}
	}
}
