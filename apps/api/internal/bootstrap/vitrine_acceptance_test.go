package bootstrap_test

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestVitrinePurchaseAndManagement(t *testing.T) {
	seed := commerceSeed()
	var raster bytes.Buffer
	if err := png.Encode(&raster, image.NewRGBA(image.Rect(0, 0, 6, 8))); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"main-desktop", "main-mobile"} {
		seed.BannerAssets = append(seed.BannerAssets, content.BannerAsset{ID: id, Data: raster.Bytes(), Width: 6, Height: 8})
	}
	published := backoffice.HomeSectionConfig{Kind: backoffice.HomeBannerSingle, Title: "بنر منتشرشده", Description: "نسخهٔ عمومی", Banners: []backoffice.HomeBannerItem{{DesktopID: "main-desktop", MobileID: "main-mobile", Link: "/search"}}}
	draft := published
	draft.Title = "پیش‌نویس خصوصی"
	seed.HomeSections = &backoffice.HomeSectionsState{
		Items: []backoffice.HomeSectionRecord{
			{ID: "main-banner", Version: 2, Draft: draft, Published: &published, AssetIDs: []string{"main-desktop", "main-mobile"}},
			{ID: "private-banner", Version: 1, Draft: draft},
		},
		Order: []string{"main-banner"}, LayoutVersion: 1,
	}
	seed.Stores[0].Name = "فروشگاه آزمایشی"
	seed.Access.Roles = append(seed.Access.Roles, identity.RoleDefinition{ID: "vitrine-editor", Name: "ویرایش محتوا", Scope: identity.ScopeStore, Permissions: []string{"products.content.write"}, Version: 1})
	seed.Access.Grants = append(seed.Access.Grants,
		identity.RoleGrant{UserID: "seller-test", StoreID: "s1", RoleID: "vitrine-editor"},
		identity.RoleGrant{UserID: "other-seller", StoreID: "s2", RoleID: "vitrine-editor"})
	seed.Users = append(seed.Users, backoffice.User{ID: "other-seller", Name: "فروشنده دوم", Phone: "09120000003", Active: true, SellerOnly: true})
	seed.StoreMemberships = append(seed.StoreMemberships, identity.StoreMembership{UserID: "other-seller", StoreID: "s2"})
	seed.Products = append(seed.Products, catalog.Product{ID: "gold-product", Name: "طلای آزمایشی", CategoryID: "gold", Status: "published", Version: 1})
	seed.Variants = append(seed.Variants, catalog.Variant{ID: "gold-variant", ProductID: "gold-product", Version: 1})
	seed.Offers = append(seed.Offers,
		catalog.Offer{ID: "other-offer", ProductID: "product", VariantID: "variant", StoreID: "s2", Price: 500000, Stock: 4, Version: 1},
		catalog.Offer{ID: "gold-offer", ProductID: "gold-product", VariantID: "gold-variant", StoreID: "s2", Price: 3000000, Stock: 4, Version: 1})

	t.Run("memory", func(t *testing.T) { acceptVitrines(t, backofficememory.New(seed)) })
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("MARKETPLACE_TEST_POSTGRES_URL")
		if dsn == "" {
			t.Skip("PostgreSQL integration requires a test DSN")
		}
		ctx := context.Background()
		control, err := pgx.Connect(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer control.Close(ctx)
		schema := pgx.Identifier{"vitrine_test_" + strconv.FormatInt(time.Now().UnixNano(), 36)}.Sanitize()
		if _, err := control.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
			t.Fatal(err)
		}
		defer control.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatal(err)
		}
		cfg.ConnConfig.RuntimeParams["search_path"] = schema
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		if err := postgresrepo.Migrate(ctx, pool, os.DirFS(filepath.Join("..", "..", "..", "..", "db", "migrations"))); err != nil {
			t.Fatal(err)
		}
		repo, err := postgresrepo.NewReview(ctx, pool, seed)
		if err != nil {
			t.Fatal(err)
		}
		acceptVitrines(t, repo)
	})
}

func acceptVitrines(t *testing.T, repo backoffice.Repository) {
	t.Helper()
	ctx := context.Background()
	cfg := gatewaySettingsConfig()
	cfg.StorefrontVitrineBaseDomain = "fixture.test"
	cfg.StorefrontVitrineMainHosts = "shop.fixture.test,localhost"
	cfg.StorefrontPublicBaseURL = "https://shop.fixture.test"
	cfg.PaymentPublicBaseURL = "http://localhost:5197"
	cfg.WebRoot = t.TempDir()
	html := `<!doctype html><html><head><!--cherriva-page-meta:start--><title>Cherriva</title><!--cherriva-page-meta:end--></head><body></body></html>`
	if err := os.WriteFile(filepath.Join(cfg.WebRoot, "index.html"), []byte(html), 0600); err != nil {
		t.Fatal(err)
	}
	staff := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	cfg.WebSurface = "storefront"
	web := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	on := func(host string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Host = host
			web.ServeHTTP(w, r)
		})
	}
	admin, editor := login(t, staff, "09000000001"), sellerLogin(t, staff, "09120000002")
	other, viewer := sellerLogin(t, staff, "09120000003"), login(t, staff, "09000000005")
	call := func(h http.Handler, token, method, path string, input any, key string, status int) []byte {
		return commerceHTTP(t, h, token, "", method, path, input, key, status)
	}
	gateway := backoffice.GatewaySettingsInput{Provider: "digipay", Name: "دیجی‌پی", Active: true, AllCategories: true, Values: map[string]string{"plan_loan": "true"}, MinToman: "0"}
	call(staff, admin, "POST", "/backoffice/commerce/gateways", gateway, "vitrine-gateway", 200)
	sales := readJSON[backoffice.SalesDirectory](t, call(staff, admin, "GET", "/backoffice/commerce/sales", nil, "", 200))
	const loan = "gateway:digipay:loan"
	sales.Methods = append(sales.Methods, commerce.SalesMethod{ID: "loan", Name: "اقساطی", Active: true, PaymentMethodIDs: []string{loan}})
	call(staff, admin, "PUT", "/backoffice/commerce/sales", sales.SalesSettings, "vitrine-sale", 200)

	goldInput := backoffice.VitrineSettingsInput{Kind: "category", Theme: "gold", Subdomain: "gold", CategoryIDs: []string{"gold"}, Palette: backoffice.VitrinePalette{Primary: "#785300"}}
	call(staff, viewer, "POST", "/backoffice/vitrines", goldInput, "", 403)
	bad := goldInput
	bad.CategoryIDs = []string{"unknown"}
	call(staff, admin, "POST", "/backoffice/vitrines", bad, "", 400)
	bad = goldInput
	bad.Subdomain = "shop"
	call(staff, admin, "POST", "/backoffice/vitrines", bad, "", 400)
	gold := readJSON[backoffice.Vitrine](t, call(staff, admin, "POST", "/backoffice/vitrines", goldInput, "", 200))
	goldWeb := on(gold.CanonicalHost)
	call(goldWeb, "", "GET", "/", nil, "", 404)
	call(goldWeb, "", "GET", "/.well-known/cherriva-vitrine", nil, "", 200)
	if body := call(staff, admin, "POST", "/backoffice/vitrines", goldInput, "", 409); !strings.Contains(string(body), "vitrine_domain_taken") {
		t.Fatal("missing explicit duplicate domain error")
	}

	sellerInput := backoffice.VitrineSettingsInput{Kind: "seller", Name: "استودیو آزمون", Theme: "digital", Subdomain: "studio", CustomHost: "studio-shop.test", StoreID: "s1", PaymentMethodIDs: []string{loan}, ShippingMethodIDs: []string{"post"}}
	seller := readJSON[backoffice.Vitrine](t, call(staff, admin, "POST", "/backoffice/vitrines", sellerInput, "", 200))
	goldStaff, sellerStaff := "/backoffice/vitrines/"+gold.ID, "/seller/vitrines/"+seller.ID
	sellerAdmin := "/backoffice/vitrines/" + seller.ID
	listFor := func(token string) []backoffice.Vitrine {
		return readJSON[backoffice.VitrineDirectory](t, call(staff, token, "GET", "/seller/vitrines", nil, "", 200)).Items
	}
	if len(listFor(editor)) != 0 {
		t.Fatal("seller saw the menu before administrator enabled it")
	}
	call(staff, editor, "GET", sellerStaff+"/sections", nil, "", 404)
	sellerInput.Version, sellerInput.SellerReady, sellerInput.Published = seller.Version, true, true
	seller = readJSON[backoffice.Vitrine](t, call(staff, admin, "PUT", sellerAdmin, sellerInput, "", 200))
	if len(listFor(editor)) != 1 || len(listFor(other)) != 0 {
		t.Fatal("seller directory did not enforce store assignment")
	}
	call(staff, other, "GET", sellerStaff+"/sections", nil, "", 404)
	call(staff, editor, "GET", "/seller/vitrines/"+gold.ID+"/sections", nil, "", 404)
	call(staff, editor, "PUT", sellerAdmin, sellerInput, "", 401)
	call(on(sellerInput.CustomHost), "", "GET", "/.well-known/cherriva-vitrine", nil, "", 404)

	makeSections := func(token, base, label string, reverse bool) []string {
		t.Helper()
		for _, suffix := range []string{"-الف", "-ب"} {
			config := backoffice.HomeSectionConfig{Kind: backoffice.HomeCircles, Title: label + suffix, Description: "سکشن آزمایشی", Circles: []backoffice.HomeCircleItem{{Title: "یک مورد", Link: "/search", Icon: "mobile"}}}
			call(staff, token, "POST", base+"/sections", backoffice.Command{Action: "home-section.save", HomeSection: &config}, "", 204)
		}
		rows := readJSON[backoffice.HomeSectionList](t, call(staff, token, "GET", base+"/sections", nil, "", 200))
		order := []string{rows.Items[0].ID, rows.Items[1].ID}
		if reverse {
			order[0], order[1] = order[1], order[0]
		}
		call(staff, token, "POST", base+"/sections", backoffice.Command{Action: "home-section.layout", Version: rows.LayoutVersion, HomeOrder: &order}, "", 204)
		preview := readJSON[backoffice.VitrinePreview](t, call(staff, token, "GET", base+"/preview", nil, "", 200))
		assertVitrineSectionOrder(t, preview.Home, order)
		for _, row := range rows.Items {
			call(staff, token, "POST", base+"/sections", backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: row.Version, Value: "publish"}, "", 204)
		}
		return order
	}
	sellerWeb := on("studio.fixture.test")
	if body := call(sellerWeb, "", "GET", "/storefront/home", nil, "", 200); strings.Contains(string(body), "استودیو-الف") {
		t.Fatal("private composition exposed on the home page")
	}
	goldOrder := makeSections(admin, goldStaff, "طلا", false)
	sellerOrder := makeSections(editor, sellerStaff, "استودیو", true)
	finder := repo.(backoffice.VitrineRepository)
	gold, _ = finder.Vitrine(ctx, gold.ID)
	goldInput.Version, goldInput.Published = gold.Version, true
	call(staff, admin, "PUT", goldStaff, goldInput, "", 200)
	assertVitrineSectionOrder(t, readJSON[backoffice.HomePage](t, call(goldWeb, "", "GET", "/storefront/home", nil, "", 200)), goldOrder)
	assertVitrineSectionOrder(t, readJSON[backoffice.HomePage](t, call(sellerWeb, "", "GET", "/storefront/home", nil, "", 200)), sellerOrder)
	mainWeb := on("shop.fixture.test")
	body := call(mainWeb, "", "GET", "/storefront/home", nil, "", 200)
	if strings.Contains(string(body), "استودیو-") || strings.Contains(string(body), "طلا-") {
		t.Fatal("scoped composition leaked into the main home")
	}

	seller, _ = finder.Vitrine(ctx, seller.ID)
	// A copy is a distinct draft with privately scoped media. Publishing the
	// copy on one site does not change the main home or expose it on another.
	copyPath := sellerStaff + "/sections/copy"
	copyInput := map[string]string{"source_id": "main-banner"}
	sectionDirectory := readJSON[backoffice.VitrineSectionDirectory](t, call(staff, editor, "GET", sellerStaff+"/sections", nil, "", 200))
	if len(sectionDirectory.CopySources) != 1 || sectionDirectory.CopySources[0].Title != "بنر منتشرشده" {
		t.Fatalf("private main draft leaked in the copy directory: %+v", sectionDirectory.CopySources)
	}
	call(staff, other, "POST", copyPath, copyInput, "", 404)
	call(staff, editor, "POST", copyPath, map[string]string{"source_id": "private-banner"}, "", 404)
	copied := readJSON[backoffice.HomeSectionRecord](t, call(staff, editor, "POST", copyPath, copyInput, "", 200))
	asset := copied.Draft.Banners[0]
	if copied.Published != nil || copied.ID == "main-banner" || copied.Draft.Title != "بنر منتشرشده" || asset.DesktopID == "main-desktop" || asset.MobileID == "main-mobile" || asset.DesktopID == asset.MobileID {
		t.Fatal("copy did not create an independent published-source draft")
	}
	call(staff, editor, "GET", sellerStaff+"/assets/"+asset.DesktopID, nil, "", 200)
	call(staff, other, "GET", sellerStaff+"/assets/"+asset.DesktopID, nil, "", 404)
	publicAsset := "/content/banner-media/" + asset.DesktopID
	call(sellerWeb, "", "GET", publicAsset, nil, "", 404)
	call(staff, editor, "POST", sellerStaff+"/sections", backoffice.Command{Action: "home-section.publish", Target: copied.ID, Version: copied.Version, Value: "publish-and-place"}, "", 204)
	layout := append(sellerOrder, copied.ID)
	assertVitrineSectionOrder(t, readJSON[backoffice.HomePage](t, call(sellerWeb, "", "GET", "/storefront/home", nil, "", 200)), layout)
	call(staff, editor, "POST", sellerStaff+"/sections", backoffice.Command{Action: "home-section.publish", Target: copied.ID, Version: copied.Version + 1, Value: "publish-and-place"}, "", 204)
	assertVitrineSectionOrder(t, readJSON[backoffice.HomePage](t, call(sellerWeb, "", "GET", "/storefront/home", nil, "", 200)), layout)
	call(sellerWeb, "", "GET", publicAsset, nil, "", 200)
	call(goldWeb, "", "GET", publicAsset, nil, "", 404)
	assertVitrineSectionOrder(t, readJSON[backoffice.HomePage](t, call(mainWeb, "", "GET", "/storefront/home", nil, "", 200)), []string{"main-banner"})
	type presetSelection struct {
		base  string
		token string
		theme string
	}
	call(staff, other, "POST", sellerStaff+"/sections/presets", map[string]string{"theme": "digital"}, "", 404)
	call(staff, editor, "POST", sellerStaff+"/sections/presets", map[string]string{"theme": "unknown"}, "", 400)
	for _, selection := range []presetSelection{{goldStaff, admin, "gold"}, {sellerStaff, editor, "digital"}, {goldStaff, admin, "pet"}} {
		path := selection.base + "/sections/presets"
		input := map[string]string{"theme": selection.theme}
		presets := readJSON[[]backoffice.HomeSectionRecord](t, call(staff, selection.token, "POST", path, input, "", 200))
		again := readJSON[[]backoffice.HomeSectionRecord](t, call(staff, selection.token, "POST", path, input, "", 200))
		if len(presets) != 2 || len(again) != 2 || len(presets[0].Draft.Banners) != 1 || len(presets[1].Draft.Banners) != 2 {
			t.Fatalf("incomplete %s preset: %+v", selection.theme, presets)
		}
		for i, record := range presets {
			if record.Published != nil || record.ID != again[i].ID || !slices.Equal(record.AssetIDs, again[i].AssetIDs) {
				t.Fatalf("preset retry changed draft or media: %+v / %+v", record, again[i])
			}
			for _, media := range record.AssetIDs {
				call(staff, selection.token, "GET", selection.base+"/assets/"+media, nil, "", 200)
			}
		}
	}
	assertVitrineSectionOrder(t, readJSON[backoffice.HomePage](t, call(sellerWeb, "", "GET", "/storefront/home", nil, "", 200)), layout)
	seller, _ = finder.Vitrine(ctx, seller.ID)

	var raster, bodyBuffer bytes.Buffer
	if err := png.Encode(&raster, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	form := multipart.NewWriter(&bodyBuffer)
	if err := form.WriteField("version", strconv.Itoa(seller.Version)); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", "test.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(raster.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	upload := httptest.NewRequest("POST", sellerStaff+"/logo", &bodyBuffer)
	upload.Header.Set("Authorization", "Bearer "+editor)
	upload.Header.Set("Content-Type", form.FormDataContentType())
	uploaded := httptest.NewRecorder()
	staff.ServeHTTP(uploaded, upload)
	if uploaded.Code != 200 {
		t.Fatalf("upload status %d: %s", uploaded.Code, uploaded.Body)
	}
	seller, _ = finder.Vitrine(ctx, seller.ID)
	call(sellerWeb, "", "GET", seller.LogoURL, nil, "", 200)
	call(goldWeb, "", "GET", seller.LogoURL, nil, "", 404)
	for _, path := range []string{"/", "/login", "/cart", "/checkout"} {
		res := httptest.NewRecorder()
		sellerWeb.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != 200 {
			t.Fatalf("storefront shell %s: %d", path, res.Code)
		}
		body := res.Body.Bytes()
		if !strings.Contains(string(body), `id="initial-vitrine"`) || !strings.Contains(string(body), "<title>استودیو آزمون</title>") {
			t.Fatalf("seller identity missing in shell %s", path)
		}
	}
	product := readJSON[backoffice.ProductDetail](t, call(sellerWeb, "", "GET", "/storefront/products/product", nil, "", 200))
	if len(product.Offers) != 1 || product.Offers[0].StoreName != "فروشگاه آزمایشی" || product.Offers[0].Price == nil || *product.Offers[0].Price != 1000000 {
		t.Fatalf("seller PDP contains the wrong offer: %+v", product.Offers)
	}
	listing := readJSON[backoffice.ListingResult](t, call(sellerWeb, "", "GET", "/storefront/catalog", nil, "", 200))
	if len(listing.Products) != 1 || listing.Products[0].Name != product.Name {
		t.Fatal("seller listing included a product from the other store")
	}
	call(goldWeb, "", "GET", "/storefront/products/product", nil, "", 404)
	call(sellerWeb, "", "GET", "/storefront/products/gold-product", nil, "", 404)

	// Domain control is a repository fixture in the test. The browser check
	// uses a certificate in production, and no external DNS is used here.
	seller.Domains[1].Verified = true
	seller, err = finder.SaveVitrine(ctx, seller, seller.Version)
	if err != nil {
		t.Fatal(err)
	}
	customWeb := on(sellerInput.CustomHost)
	redirect := httptest.NewRecorder()
	customWeb.ServeHTTP(redirect, httptest.NewRequest("GET", "/?campaign=test", nil))
	if redirect.Code != 308 || redirect.Header().Get("Location") != "https://studio.fixture.test/?campaign=test" {
		t.Fatal("verified alias did not redirect to its own canonical host", redirect.Code)
	}
	proof := readJSON[map[string]string](t, call(customWeb, "", "GET", "/.well-known/cherriva-vitrine", nil, "", 200))
	if proof["id"] != seller.ID || proof["host"] != sellerInput.CustomHost {
		t.Fatal("incorrect domain ownership response", proof)
	}
	buyer := loginAt(t, mainWeb, "storefront", "09000000005")["token"].(string)
	addr := readJSON[commerce.Address](t, call(mainWeb, buyer, "POST", "/storefront/account/addresses", backoffice.AddressInput{Recipient: "گیرنده ساختگی", RecipientSelf: new(bool), RecipientNationalID: "0013547895", Phone: "09000000111", Province: "تهران", City: "تهران", Street: "نشانی ساختگی آزمون", PostalCode: "1234567890", HouseNumber: "12"}, "vitrine-address", 200))
	sellerCart := readJSON[backoffice.CartView](t, call(sellerWeb, buyer, "GET", "/storefront/cart", nil, "", 200))
	call(sellerWeb, buyer, "POST", "/storefront/cart", backoffice.CartMutation{Action: "add", OfferID: "other-offer", Quantity: 1, Version: sellerCart.Version}, "vitrine-cross-cart", 404)
	makeOrder := func(h http.Handler, name, offerID, store string) backoffice.PurchaseView {
		t.Helper()
		cart := readJSON[backoffice.CartView](t, call(h, buyer, "GET", "/storefront/cart", nil, "", 200))
		if len(cart.Items) != 0 {
			t.Fatal("cart contents crossed storefronts")
		}
		cart = readJSON[backoffice.CartView](t, call(h, buyer, "POST", "/storefront/cart", backoffice.CartMutation{Action: "add", OfferID: offerID, Quantity: 1, Version: cart.Version}, name+"-cart", 200))
		quote := backoffice.QuoteInput{ContractVersion: 2, CartVersion: cart.Version, AddressID: addr.ID, Shipping: map[string]string{store: "post"}, WalletToman: "0", PaymentMethodID: loan}
		q := readJSON[backoffice.QuoteView](t, call(h, buyer, "POST", "/storefront/checkout/quotes", quote, name+"-quote", 200))
		return readJSON[backoffice.PurchaseView](t, call(h, buyer, "POST", "/storefront/checkout/purchases", backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman, TermsDigest: q.TermsDigest}, name+"-order", 200))
	}
	mainOrder := makeOrder(mainWeb, "main", "other-offer", "s2")
	goldPurchase := makeOrder(goldWeb, "gold", "gold-offer", "s2")
	sellerPurchase := makeOrder(sellerWeb, "studio", "offer", "s1")
	call(goldWeb, buyer, "GET", "/storefront/account/orders/"+sellerPurchase.Number, nil, "", 404)
	gatewayResult := readJSON[backoffice.GatewayStartResult](t, call(sellerWeb, buyer, "POST", "/storefront/checkout/purchases/"+sellerPurchase.ID+"/gateway-payment", backoffice.GatewayStartInput{}, "vitrine-payment", 200))
	testPage := httptest.NewRecorder()
	web.ServeHTTP(testPage, httptest.NewRequest("GET", gatewayResult.RedirectURL, nil))
	if testPage.Code != 200 {
		t.Fatal("simulated gateway page", testPage.Code)
	}
	fields := url.Values{}
	for _, pair := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`).FindAllStringSubmatch(testPage.Body.String(), -1) {
		fields.Set(pair[1], pair[2])
	}
	fields.Set("result", "success")

	sellerInput.Version, sellerInput.Name, sellerInput.CustomPrimary = seller.Version, "نام تازهٔ ویترین", true
	seller = readJSON[backoffice.Vitrine](t, call(staff, admin, "PUT", sellerAdmin, sellerInput, "", 200))
	for range 2 {
		res := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "http://localhost:5197/payments/digipay/callback", strings.NewReader(fields.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		web.ServeHTTP(res, req)
		location := "https://studio-shop.test/checkout/payment-result/" + sellerPurchase.Number + "?payment=" + url.QueryEscape(gatewayResult.AttemptID)
		if res.Code != 303 || res.Header().Get("Location") != location {
			t.Fatalf("callback did not return to current site: %d %s", res.Code, res.Header().Get("Location"))
		}
	}
	paid := readJSON[backoffice.PurchaseView](t, call(customWeb, buyer, "GET", "/storefront/account/orders/"+sellerPurchase.Number, nil, "", 200))
	if paid.PaymentStatus != "paid" || paid.Vitrine.Name != "استودیو آزمون" || paid.Vitrine.Host != "studio.fixture.test" || paid.Vitrine.ID != seller.ID {
		t.Fatalf("wrong historical purchase origin or payment: %+v", paid.Vitrine)
	}
	page := readJSON[backoffice.OrderWorkspacePage](t, call(staff, admin, "GET", "/backoffice/order-workspace", nil, "", 200))
	want := map[string]backoffice.VitrineOrderOrigin{mainOrder.Number: mainOrder.Vitrine, goldPurchase.Number: goldPurchase.Vitrine, sellerPurchase.Number: sellerPurchase.Vitrine}
	if mainOrder.Vitrine.ID != "" || mainOrder.Vitrine.Name != "چریوا" || goldPurchase.Vitrine.ID != gold.ID || goldPurchase.Vitrine.Host != gold.CanonicalHost {
		t.Fatal("main and gold purchase origins were not distinguished")
	}
	for _, row := range page.Items {
		if row.Vitrine != want[row.Number] {
			t.Fatalf("wrong staff origin for %s: %+v", row.Number, row.Vitrine)
		}
		delete(want, row.Number)
	}
	if len(want) != 0 {
		t.Fatal("orders missing from backoffice", want)
	}
	detail := readJSON[backoffice.OrderWorkspaceDetail](t, call(staff, admin, "GET", "/backoffice/order-workspace/"+sellerPurchase.ID, nil, "", 200))
	if detail.Purchase == nil || detail.Purchase.Vitrine != paid.Vitrine {
		t.Fatal("order workspace detail lost historical origin")
	}
	sellerInput.Version, sellerInput.SellerReady = seller.Version, false
	call(staff, admin, "PUT", sellerAdmin, sellerInput, "", 200)
	if len(listFor(editor)) != 0 {
		t.Fatal("seller access remained after revocation")
	}
	call(staff, editor, "GET", sellerStaff+"/preview", nil, "", 404)
}

func assertVitrineSectionOrder(t *testing.T, next backoffice.HomePage, ids []string) {
	t.Helper()
	if next.Managed == nil || len(*next.Managed) != len(ids) {
		t.Fatalf("wrong number of sections: %+v", next.Managed)
	}
	for i, section := range *next.Managed {
		if section.ID != ids[i] {
			t.Fatal("incorrect independent section order", section.ID, ids)
		}
	}
}

func TestVitrineDirectoryAdvertisesLocalPreviewPort(t *testing.T) {
	cfg := gatewaySettingsConfig()
	cfg.StorefrontVitrineBaseDomain = "localhost"
	cfg.StorefrontPublicBaseURL = "http://localhost:5197"
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, backofficememory.New(commerceSeed()))
	admin := login(t, h, "09000000001")
	out := readJSON[struct {
		LocalURL string `json:"local_storefront_url"`
	}](t,
		commerceHTTP(t, h, admin, "", "GET", "/backoffice/vitrines", nil, "", 200))
	if out.LocalURL != "http://localhost:5197" {
		t.Fatal("local storefront URL was not advertised", out.LocalURL)
	}
}
