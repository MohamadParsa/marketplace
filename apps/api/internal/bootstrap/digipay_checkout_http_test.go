package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestDigipayLoopbackProviderHTTPFullRoundTrip(t *testing.T) {
	cfg := gatewaySettingsConfig()
	cfg.PaymentPublicBaseURL = "http://localhost:5197"
	repo := backofficememory.New(commerceSeed())
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	admin := login(t, h, "09000000001")
	buyer := loginAt(t, h, "storefront", "09000000005")["token"].(string)
	post := func(tok, path string, body any, key string) []byte {
		return commerceHTTP(t, h, tok, "", http.MethodPost, path, body, key, 200)
	}
	g := backoffice.GatewaySettingsInput{Provider: "digipay", Name: "دیجی‌پی", Active: true, MinToman: "0", AllCategories: true,
		Values: map[string]string{"plan_loan": "true"},
	}
	post(admin, "/backoffice/commerce/gateways", g, "dg-http-setup")
	sales := readJSON[backoffice.SalesDirectory](t, commerceHTTP(t, h, admin, "", http.MethodGet, "/backoffice/commerce/sales", nil, "", 200))
	sales.Methods = append(sales.Methods, commerce.SalesMethod{ID: "loan", Name: "اقساطی", Active: true, MarkupBPS: 500, PaymentMethodIDs: []string{"gateway:digipay:loan"}})
	commerceHTTP(t, h, admin, "", http.MethodPut, "/backoffice/commerce/sales", sales.SalesSettings, "dg-http-sale", 200)
	cart := readJSON[backoffice.CartView](t, commerceHTTP(t, h, buyer, "", http.MethodGet, "/storefront/cart", nil, "", 200))
	cart = readJSON[backoffice.CartView](t, post(buyer, "/storefront/cart", backoffice.CartMutation{Action: "add", OfferID: "offer", Quantity: 1, Version: cart.Version}, "dg-http-cart"))
	addr := readJSON[commerce.Address](t, post(buyer, "/storefront/account/addresses", backoffice.AddressInput{Recipient: "گیرنده ساختگی", RecipientSelf: new(bool), RecipientNationalID: "0013547895", Phone: "09000000111", Province: "تهران", City: "تهران", Street: "نشانی ساختگی آزمون", PostalCode: "1234567890", HouseNumber: "12"}, "dg-http-address"))
	q := readJSON[backoffice.QuoteView](t, post(buyer, "/storefront/checkout/quotes", backoffice.QuoteInput{ContractVersion: 2, CartVersion: cart.Version, AddressID: addr.ID, Shipping: map[string]string{"s1": "post"}, WalletToman: "0", PaymentMethodID: "gateway:digipay:loan"}, "dg-http-quote"))
	order := readJSON[backoffice.PurchaseView](t, post(buyer, "/storefront/checkout/purchases", backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman, TermsDigest: q.TermsDigest}, "dg-http-order"))
	result := readJSON[backoffice.GatewayStartResult](t, post(buyer, "/storefront/checkout/purchases/"+order.ID+"/gateway-payment", backoffice.GatewayStartInput{}, "dg-http-gateway"))
	testPage := httptest.NewRecorder()
	h.ServeHTTP(testPage, httptest.NewRequest(http.MethodGet, result.RedirectURL, nil))
	if testPage.Code != 200 || !strings.Contains(testPage.Body.String(), "شبیه‌ساز محلی") || !strings.Contains(testPage.Body.String(), "وام دیجی‌پی") {
		t.Fatal("wrong simulator page", testPage.Code)
	}
	fields := url.Values{}
	for _, pair := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`).FindAllStringSubmatch(testPage.Body.String(), -1) {
		fields.Set(pair[1], pair[2])
	}
	if fields.Get("type") != "5" || fields.Get("amount") != "1150000" || fields.Get("plan") != "loan" {
		t.Fatal("incorrect redirect inputs")
	}
	fields.Set("result", "success")
	for i := 0; i < 2; i++ {
		write := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://localhost:5197/payments/digipay/callback", strings.NewReader(fields.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.ServeHTTP(write, req)
		if write.Code != 303 || write.Header().Get("Location") != "/checkout/payment-result/"+order.Number+"?payment="+url.QueryEscape(result.AttemptID) || write.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("callback failed", write.Code)
		}
	}
	paid := readJSON[backoffice.PurchaseView](t, commerceHTTP(t, h, buyer, "", http.MethodGet, "/storefront/account/orders/"+order.Number, nil, "", 200))
	if paid.PaymentStatus != "paid" {
		t.Fatal("verified payment not visible to the buyer")
	}
	receiptPath := "/storefront/account/orders/" + order.Number + "/payment-result/" + result.AttemptID
	receipt := readJSON[backoffice.OrderPaymentResult](t, commerceHTTP(t, h, buyer, "", http.MethodGet, receiptPath, nil, "", http.StatusOK))
	if receipt.OrderNumber != order.Number || receipt.Status != "paid" || !strings.HasPrefix(receipt.TrackingNumber, "TEST-") || receipt.GatewayMessage != "" {
		t.Fatalf("unexpected receipt: %+v", receipt)
	}
	commerceHTTP(t, h, "", "", http.MethodGet, receiptPath, nil, "", http.StatusUnauthorized)
	commerceHTTP(t, h, buyer, "", http.MethodGet, receiptPath+"unknown", nil, "", http.StatusNotFound)
	state, err := repo.Snapshot(context.Background())
	if err != nil || len(state.Commerce.Entries) != 0 || len(state.Commerce.Messages) != 0 {
		t.Fatal("simulated funding or announcements leaked", err)
	}
	noPublicAccess := httptest.NewRecorder()
	h.ServeHTTP(noPublicAccess, httptest.NewRequest(http.MethodGet, strings.Replace(result.RedirectURL, "localhost:5197", "checkout.example.test", 1), nil))
	if noPublicAccess.Code != 404 {
		t.Fatal("simulator available on public host")
	}
}
