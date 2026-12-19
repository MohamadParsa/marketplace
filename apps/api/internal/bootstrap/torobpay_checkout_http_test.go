package bootstrap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestTorobPayLoopbackOrderAndPaymentResult(t *testing.T) {
	for _, outcome := range []string{"success", "failure"} {
		t.Run(outcome, func(t *testing.T) {
			cfg := gatewaySettingsConfig()
			cfg.PaymentPublicBaseURL = "http://localhost:5197"
			seed := commerceSeed()
			seed.Commerce.Sales = &commerce.SalesSettings{Version: 1, Methods: []commerce.SalesMethod{
				{ID: "cash", Name: "نقدی", Active: true, PaymentMethodIDs: []string{"card-transfer"}},
				{ID: "credit", Name: "اعتباری", Active: true, MarkupBPS: 1700},
			}}
			repo := backofficememory.New(seed)
			h := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
			admin := login(t, h, "09000000001")
			buyer := loginAt(t, h, "storefront", "09000000005")["token"].(string)
			post := func(actor, path string, body any, key string) []byte {
				return commerceHTTP(t, h, actor, "", http.MethodPost, path, body, key, http.StatusOK)
			}
			g := backoffice.GatewaySettingsInput{Provider: "torobpay", Name: "ترب‌پی", Active: true, MinToman: "20000",
				AllCategories: true, Values: map[string]string{"environment": "sandbox"}}
			post(admin, "/backoffice/commerce/gateways", g, "torob-config")
			sales := readJSON[backoffice.SalesDirectory](t, commerceHTTP(t, h, admin, "", http.MethodGet, "/backoffice/commerce/sales", nil, "", http.StatusOK))
			if len(sales.Methods) != 2 || !slices.Contains(sales.Methods[0].PaymentMethodIDs, "gateway:torobpay") ||
				slices.Contains(sales.Methods[1].PaymentMethodIDs, "gateway:torobpay") {
				t.Fatal("TorobPay must belong to cash sales only")
			}
			cart := readJSON[backoffice.CartView](t, commerceHTTP(t, h, buyer, "", http.MethodGet, "/storefront/cart", nil, "", http.StatusOK))
			cart = readJSON[backoffice.CartView](t, post(buyer, "/storefront/cart", backoffice.CartMutation{Action: "add", OfferID: "offer", Quantity: 1, Version: cart.Version}, "torob-cart"))
			addr := readJSON[commerce.Address](t, post(buyer, "/storefront/account/addresses", backoffice.AddressInput{
				Recipient: "گیرنده ساختگی", RecipientSelf: new(bool), RecipientNationalID: "0013547895",
				Phone: "09000000111", Province: "تهران", City: "تهران", Street: "نشانی ساختگی آزمون", PostalCode: "1234567890", HouseNumber: "12",
			}, "torob-address"))
			input := backoffice.QuoteInput{ContractVersion: 2, CartVersion: cart.Version, AddressID: addr.ID,
				Shipping: map[string]string{"s1": "post"}, WalletToman: "0", PaymentMethodID: "gateway:torobpay"}
			preview := readJSON[backoffice.CheckoutPreview](t, post(buyer, "/storefront/checkout/preview", input, ""))
			found := false
			for _, m := range preview.Methods {
				found = found || m.ID == input.PaymentMethodID && m.Eligible
			}
			if !found {
				t.Fatal("TorobPay was not available at checkout")
			}
			q := readJSON[backoffice.QuoteView](t, post(buyer, "/storefront/checkout/quotes", input, "torob-quote"))
			if q.SalesMethod == nil || q.SalesMethod.ID != "cash" || q.SubtotalToman != q.CashSubtotalToman || q.TotalToman != "110000" {
				t.Fatal("TorobPay did not use the cash quote", q.SubtotalToman, q.CashSubtotalToman, q.TotalToman)
			}
			order := readJSON[backoffice.PurchaseView](t, post(buyer, "/storefront/checkout/purchases",
				backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman, TermsDigest: q.TermsDigest}, "torob-place-order"))
			attempt := readJSON[backoffice.GatewayStartResult](t, post(buyer, "/storefront/checkout/purchases/"+order.ID+"/gateway-payment",
				backoffice.GatewayStartInput{}, "torob-start-payment"))
			testURL, err := url.Parse(attempt.RedirectURL)
			if err != nil || testURL.Host != "localhost:5197" || testURL.Path != "/payments/torobpay/test" {
				t.Fatal("checkout did not reach local simulator", err, attempt.PaymentStatus)
			}
			page := httptest.NewRecorder()
			h.ServeHTTP(page, httptest.NewRequest(http.MethodGet, testURL.String(), nil))
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "شبیه‌ساز محلی ترب‌پی") {
				t.Fatal("simulation page unavailable", page.Code)
			}
			fields := url.Values{"attempt": {testURL.Query().Get("attempt")}, "ticket": {testURL.Query().Get("ticket")}, "result": {outcome}}
			for range 2 {
				req := httptest.NewRequest(http.MethodPost, "http://localhost:5197/payments/torobpay/test", strings.NewReader(fields.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				response := httptest.NewRecorder()
				h.ServeHTTP(response, req)
				if response.Code != http.StatusSeeOther || response.Header().Get("Location") !=
					"/checkout/payment-result/"+order.Number+"?payment="+url.QueryEscape(attempt.AttemptID) {
					t.Fatal("callback did not open the expected order result", response.Code, response.Body.String())
				}
			}
			resultPath := "/storefront/account/orders/" + order.Number + "/payment-result/" + attempt.AttemptID
			result := readJSON[backoffice.OrderPaymentResult](t, commerceHTTP(t, h, buyer, "", http.MethodGet, resultPath, nil, "", http.StatusOK))
			if outcome == "success" && (result.Status != "paid" || !strings.HasPrefix(result.TrackingNumber, "TEST-")) ||
				outcome == "failure" && (result.Status != "failed" || result.GatewayMessage == "") {
				t.Fatalf("unexpected result %+v", result)
			}
			w, err := repo.Snapshot(context.Background())
			if err != nil || len(w.Commerce.Messages) != 0 || len(w.Commerce.Entries) != 0 {
				t.Fatal("simulation caused external notifications or wallet movement", err)
			}
		})
	}
}
