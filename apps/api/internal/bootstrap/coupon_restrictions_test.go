package bootstrap_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestCouponRestrictionsHTTPRoundTripPreviewAndScope(t *testing.T) {
	repo := backofficememory.New(commerceSeed())
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, repo)
	admin := login(t, h, "09000000001")
	viewer := login(t, h, "09000000005")
	seller := sellerLogin(t, h, "09120000012")
	in := backoffice.CouponInput{Code: "SCOPED-HTTP", Name: "کوپن محدود آزمون", Active: true, Kind: "percent", Value: "10", Target: "order", AllCategories: true, MinToman: "0", MaxToman: "0", CapToman: "0", GlobalUnlimited: true, UserUnlimited: true, PlatformBPS: 5000, SaleMethodIDs: []string{"cash"}, PaymentTargets: []commerce.CouponPaymentTarget{{Kind: "method", ID: "card-transfer"}}, StoreIDs: []string{"s1"}}
	call := func(token, path string, body any, key string, status int) []byte {
		return commerceHTTP(t, h, token, "", "POST", path, body, key, status)
	}
	call(seller, "/backoffice/commerce/coupons", in, "seller", 401)
	call(viewer, "/backoffice/commerce/coupons", in, "viewer", 403)
	var saved backoffice.CouponView
	if e := json.Unmarshal(call(admin, "/backoffice/commerce/coupons", in, "save", 200), &saved); e != nil {
		t.Fatal(e)
	}
	if len(saved.StoreIDs) != 1 || len(saved.PaymentTargets) != 1 || len(saved.SaleMethodIDs) != 1 {
		t.Fatal("typed restrictions lost")
	}
	dir := commerceHTTP(t, h, admin, "", "GET", "/backoffice/commerce/coupons", nil, "", 200)
	if !strings.Contains(string(dir), `"choices"`) || strings.Contains(string(dir), "encrypted_credentials") {
		t.Fatal("invalid/private choice directory")
	}
	preview := backoffice.CouponPreviewInput{CouponID: saved.ID, OfferID: "offer", Quantity: 1, ShippingToman: "10000", PaymentMethodID: "card-transfer", WalletToman: "0"}
	call(admin, "/backoffice/commerce/coupons/preview", preview, "preview", 200)
	preview.WalletToman = "200000"
	response := call(admin, "/backoffice/commerce/coupons/preview", preview, "wallet-only", 400)
	if !strings.Contains(string(response), "coupon_payment_mismatch") {
		t.Fatal(string(response))
	}
	bad := in
	bad.Code = "INVALID-GATEWAY"
	bad.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "gateway", ID: "not-a-provider"}}
	call(admin, "/backoffice/commerce/coupons", bad, "unknown-provider", 400)
	call(seller, "/backoffice/commerce/coupons/activate", backoffice.CouponActivationInput{ID: saved.ID, Version: 1}, "seller-activation", 401)
}
