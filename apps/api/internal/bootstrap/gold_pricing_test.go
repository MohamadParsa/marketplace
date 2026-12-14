package bootstrap_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestGoldPricingPostgresCheckoutAndPolicies(t *testing.T) {
	repo, db := cachePostgres(t)
	ctx := context.Background()
	seed := commerceSeed()
	seed.IconMedia[0].Data = iconPNG(t, 8)
	seed.Categories[1].Slug = "gold"
	seed.Categories = append(seed.Categories, catalog.Category{ID: "parsian", ParentID: "gold", Slug: "gold-coin", Name: "سکه طلا", Published: true},
		catalog.Category{ID: "official-gold-coins", ParentID: "gold", Slug: "official-gold-coins", Name: "سکه‌های رسمی", Published: true})
	seed.Products[0].Model, seed.Products[0].CategoryID = "shared", "parsian"
	seed.Products = append(seed.Products, catalog.Product{ID: "coin-product", Name: "تمام سکه رسمی", CategoryID: "official-gold-coins", Model: "shared", Status: "published", Version: 1, ImageID: "photo"})
	seed.Variants = append(seed.Variants, catalog.Variant{ID: "coin-variant", ProductID: "coin-product", Version: 1})
	seed.Offers = append(seed.Offers, catalog.Offer{ID: "coin-offer", ProductID: "coin-product", VariantID: "coin-variant", StoreID: "s1", Price: 50000, Stock: 5, Version: 1})
	for i := range seed.Access.Roles {
		r := &seed.Access.Roles[i]
		if r.Scope == identity.ScopeStore && strings.Contains(strings.Join(r.Permissions, " "), "offers.price.write") {
			r.Permissions = append(r.Permissions, backoffice.GoldSellerProfilesWrite)
		}
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error { *w = seed; return nil }); err != nil {
		t.Fatal(err)
	}
	cache := backoffice.NewPublicCache(&publicMemoryCache{values: map[string][]byte{}})
	h := bootstrap.NewHTTPHandlerWithPublicCache(config.Config{Environment: "test"}, repo, cache)
	admin := login(t, h, "09000000001")
	seller := loginAt(t, h, "seller", "09120000012")["token"].(string)
	customer := loginAt(t, h, "storefront", "09000000003")["token"].(string)
	get := func(token, method, path string, input any, key string, status int) []byte {
		return commerceHTTP(t, h, token, "", method, path, input, key, status)
	}
	const gold = "/backoffice/gold-pricing"
	const sellerGold = "/seller/gold-pricing"
	get(seller, "GET", gold, nil, "", 401)
	var revision int64
	change := func(token, path string, in backoffice.GoldMutation, status int) []byte {
		in.Revision = revision
		out := get(token, "POST", path, in, "", status)
		if status == 200 {
			revision++
		}
		return out
	}
	var before, after string
	if err := db.QueryRow(ctx, "SELECT xmin::text FROM review_workspace_storage WHERE singleton").Scan(&before); err != nil {
		t.Fatal(err)
	}
	rate := backoffice.GoldRateInput{Kind: "grams", Fineness: 18, Toman: "8000000", Reason: "نرخ آزمایشی"}
	change(seller, sellerGold, backoffice.GoldMutation{Action: "publish-rate", Rate: &rate}, 403)
	gramRate := change(admin, gold, backoffice.GoldMutation{Action: "publish-rate", Rate: &rate}, 200)
	if !strings.Contains(string(gramRate), "gram:750") {
		t.Fatal(string(gramRate))
	}
	change(admin, gold, backoffice.GoldMutation{Action: "publish-rate", Rate: &backoffice.GoldRateInput{Kind: "coin", Coin: "full", Toman: "125000000", Reason: "سکه مستقل"}}, 200)
	if err := db.QueryRow(ctx, "SELECT xmin::text FROM review_workspace_storage WHERE singleton").Scan(&after); err != nil || after != before {
		t.Fatalf("publishing rates rewrote workspace: %s %s %v", before, after, err)
	}
	profile := backoffice.GoldProfile{Name: "پارسیان پایتخت", CategoryID: "parsian", Kind: "grams", ReferenceFineness: 18,
		Rows: []backoffice.GoldRow{{Label: "کارمزد", Basis: "fixed", Amount: 100000}, {Label: "سود", Basis: "subtotal", BPS: 500}}}
	grams := readJSON[backoffice.GoldProfile](t, change(admin, gold, backoffice.GoldMutation{Action: "save-profile", Profile: &profile}, 200))
	coins := readJSON[backoffice.GoldProfile](t, change(admin, gold, backoffice.GoldMutation{Action: "save-profile",
		Profile: &backoffice.GoldProfile{Name: "سکه بانکی", CategoryID: "official-gold-coins", Kind: "coin"}}, 200))
	custom := profile
	custom.StoreID = "s1"
	change(seller, sellerGold, backoffice.GoldMutation{Action: "save-profile", Profile: &custom}, 403)
	policy := &backoffice.GoldPolicy{CategoryID: "parsian", StoreID: "s1", Mode: "formula", AllowCustom: true}
	impact := readJSON[backoffice.GoldImpact](t, get(admin, "POST", gold, backoffice.GoldMutation{Action: "preview-policy", Policy: policy}, "", 200))
	if impact.Offers != 1 || impact.Unavailable != 1 {
		t.Fatalf("unexpected impact: %+v", impact)
	}
	change(admin, gold, backoffice.GoldMutation{Action: "save-policy", Policy: policy}, 200)
	change(seller, sellerGold, backoffice.GoldMutation{Action: "save-profile", Profile: &custom}, 200)
	spec := &catalog.GoldOffer{ProfileID: grams.ID, ProfileVersion: 1, Fineness: 750, WeightMG: 50}
	preview := readJSON[catalog.GoldPriceSnapshot](t, get(seller, "POST", sellerGold, backoffice.GoldMutation{
		Action: "preview-offer", OfferID: "offer", Spec: spec}, "", 200))
	if preview.BaseAmount != 4000000 || preview.Total != 4305000 || len(preview.Parts) != 2 {
		t.Fatalf("gold rounding or subtotal is wrong: %+v", preview)
	}
	updatedProfile := grams
	updatedProfile.Name, updatedProfile.CategoryID, updatedProfile.Kind = "نسخهٔ سکه", "official-gold-coins", "coin"
	updatedProfile.ReferenceFineness, updatedProfile.Rows = 0, nil
	changedProfile := readJSON[backoffice.GoldProfile](t, change(admin, gold, backoffice.GoldMutation{Action: "save-profile", Profile: &updatedProfile}, 200))
	if changedProfile.ID != grams.ID || changedProfile.Version != 2 || changedProfile.Kind != "coin" {
		t.Fatalf("profile edit did not create an independent version: %+v", changedProfile)
	}
	previous := readJSON[catalog.GoldPriceSnapshot](t, get(seller, "POST", sellerGold, backoffice.GoldMutation{
		Action: "preview-offer", OfferID: "offer", Spec: spec}, "", 200))
	if previous.ProfileVersion != 1 || previous.Total != preview.Total {
		t.Fatalf("profile edit changed a previously selectable version: %+v", previous)
	}
	stored := get(seller, "GET", sellerGold+"?product_id=product&store_id=s1", nil, "", 200)
	if strings.Contains(string(stored), "نرخ آزمایشی") {
		t.Fatal("rate audit leaked to seller")
	}
	offer := func(token, surface, id string, value *catalog.GoldOffer, key string, status int) {
		t.Helper()
		get(token, "POST", "/"+surface+"/commands", backoffice.Command{Action: "offer.price.update", Target: id, Version: 1,
			Offer: &backoffice.OfferInput{Gold: value}, IdempotencyKey: key}, "", status)
	}
	offer(seller, "seller", "offer", spec, "formula", 204)
	offer(admin, "backoffice", "coin-offer", &catalog.GoldOffer{ProfileID: coins.ID, ProfileVersion: 1, Coin: "full"}, "coin", 204)
	offerMap := func(path string) backoffice.ProductDetail {
		return readJSON[backoffice.ProductDetail](t, get("", "GET", path, nil, "", 200))
	}
	pdp := "/storefront/products/product"
	d := offerMap(pdp)
	if len(d.Offers) != 1 || *d.Offers[0].Price != 4305000 {
		t.Fatalf("formula not used in PDP: %+v", d.Offers)
	}
	d = offerMap("/storefront/products/coin-product")
	if len(d.Offers) != 1 || *d.Offers[0].Price != 1250000000 {
		t.Fatal("coin did not use independent rate", d.Offers)
	}
	list := get("", "GET", "/storefront/catalog?category=gold-coin", nil, "", 200)
	if !strings.Contains(string(list), `"price":4305000`) {
		t.Fatal(string(list))
	}
	customerCart := func() backoffice.CartView {
		return readJSON[backoffice.CartView](t, get(customer, "GET", "/storefront/cart", nil, "", 200))
	}
	cart := customerCart()
	get(customer, "POST", "/storefront/cart", backoffice.CartMutation{Action: "add", OfferID: "offer", Version: cart.Version, Quantity: 1}, "add-gold", 200)
	cart = customerCart()
	if cart.Items[0].UnitPriceToman != "430500" {
		t.Fatal(cart.Items)
	}
	address := readJSON[commerce.Address](t, get(customer, "POST", "/storefront/account/addresses", backoffice.AddressInput{HouseNumber: "12",
		RecipientSelf: new(bool), RecipientNationalID: "0013547895", Recipient: "گیرنده آزمایشی", Phone: "09000000003",
		Province: "تهران", City: "تهران", Street: "نشانی آزمون", PostalCode: "1234567890"}, "gold-address", 200))
	in := backoffice.QuoteInput{CartVersion: cart.Version, AddressID: address.ID, Shipping: map[string]string{"s1": "post"}, PaymentMethodID: "card-transfer"}
	quote := func(key string) backoffice.QuoteView {
		return readJSON[backoffice.QuoteView](t, get(customer, "POST", "/storefront/checkout/quotes", in, key, 200))
	}
	first := quote("first")
	rate.Toman = "10000000"
	change(admin, gold, backoffice.GoldMutation{Action: "publish-rate", Rate: &rate}, 200)
	if cart = customerCart(); cart.Items[0].UnitPriceToman != "535500" || !cart.Items[0].PriceChanged {
		t.Fatal(cart.Items)
	}
	accept := func(q backoffice.QuoteView, key string, status int) []byte {
		return get(customer, "POST", "/storefront/checkout/purchases", backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman}, key, status)
	}
	accept(first, "stale-gold", 409)
	purchase := readJSON[backoffice.PurchaseView](t, accept(quote("new-quote"), "fresh-gold", 200))
	rate.Toman = "12000000"
	change(admin, gold, backoffice.GoldMutation{Action: "publish-rate", Rate: &rate}, 200)
	w, err := repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range w.Orders {
		if o.CheckoutID == purchase.ID {
			item := o.Items[0]
			if item.GoldPricing == nil || item.GoldPricing.RateVersion != 2 || item.UnitPrice != 5355000 {
				t.Fatalf("order rewrote checkout snapshot: %+v", item)
			}
			goto snapshotFound
		}
	}
	t.Fatal("order not created")
snapshotFound:
	stamp, err := repo.CatalogStamp(ctx, "product")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "UPDATE catalog_gold_pricing SET expiries=ARRAY[now()-interval '1 second'] WHERE singleton"); err != nil {
		t.Fatal(err)
	}
	afterExpiry, err := repo.CatalogStamp(ctx, "product")
	if err != nil || afterExpiry.GoldExpiryEpoch != stamp.GoldExpiryEpoch+1 {
		t.Fatal("rate expiry cache stamp", err, afterExpiry)
	}
	change(admin, gold, backoffice.GoldMutation{Action: "revoke-rate", Rate: &rate}, 200)
	if d = offerMap(pdp); len(d.Offers) != 0 {
		t.Fatalf("expired rate remained purchasable: %+v", d.Offers)
	}
	d = offerMap("/storefront/products/coin-product")
	if len(d.Offers) != 1 || *d.Offers[0].Price != 1250000000 {
		t.Fatal("gram revocation affected independent coin rate")
	}
	get(admin, "POST", gold, backoffice.GoldMutation{Revision: revision - 1, Action: "publish-rate", Rate: &rate}, "", 409)
	if stamp.GoldRevision == 0 {
		t.Fatal("empty revision", stamp)
	}
}
