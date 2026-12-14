package bootstrap_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func listingFacetFixture(t *testing.T) backoffice.Workspace {
	w := listingFixture(t)
	w.Categories[0].Slug = "mobile"
	w.Categories[0].EnglishName = "Mobile"
	w.Brands = []catalog.Brand{
		{ID: "facet-apple", SlugAliases: []string{"apple-old"}, Name: "اپل", Active: true, Version: 1},
		{ID: "facet-samsung", Slug: "سامسونگ", Name: "سامسونگ", EnglishName: "Samsung", Active: true, Version: 1},
		{ID: "facet-disabled", Slug: "hidden-brand", Name: "برند پنهان آزمون", Active: false, Version: 1},
	}
	for i := range w.Stores {
		s := &w.Stores[i]
		switch s.ID {
		case "slow":
			s.Name, s.Slug = "نیلز گجت", "nilz"
		case "fast":
			s.Name, s.Slug = "اکسون", "exon"
			s.SlugAliases = []string{"exon-old"}
		}
	}
	for i := range w.Attributes {
		if w.Attributes[i].ID == "color" {
			w.Attributes[i].Options = append(w.Attributes[i].Options, "نارنجی", "مشکی")
		}
	}
	w.Products[0].BrandID = "facet-apple"
	w.Products[0].Name = "آیفون آزمون"
	w.Products[0].EnglishName = "iPhone Demo"
	w.Products = append(w.Products, catalog.Product{ID: "facet-galaxy", CategoryID: "mobile", BrandID: "facet-samsung", Name: "گلکسی آزمون", EnglishName: "Galaxy Demo", Status: "published", ImageID: "home-photo", Version: 1})
	w.Variants = append(w.Variants,
		catalog.Variant{ID: "facet-galaxy-black", ProductID: "facet-galaxy", Values: []catalog.AttributeValue{{AttributeID: "color", Value: "مشکی"}}},
		catalog.Variant{ID: "facet-iphone-orange", ProductID: "mobile", Values: []catalog.AttributeValue{{AttributeID: "color", Value: "نارنجی"}}},
	)
	w.Offers = append(w.Offers,
		catalog.Offer{ID: "facet-nilz-orange", ProductID: "mobile", VariantID: "facet-iphone-orange", StoreID: "slow", Price: 2200, RegularPrice: 2600, Stock: 2, Version: 1},
		catalog.Offer{ID: "facet-exon-orange-empty", ProductID: "mobile", VariantID: "facet-iphone-orange", StoreID: "fast", Price: 1400, Stock: 0, Version: 1},
		catalog.Offer{ID: "facet-nilz-galaxy", ProductID: "facet-galaxy", VariantID: "facet-galaxy-black", StoreID: "slow", Price: 3300, Stock: 1, Version: 1},
	)
	return w
}

func TestListingFacetHTTPContract(t *testing.T) {
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "index.html"), []byte("<title>test</title><!--cherriva-page-meta:start--><!--cherriva-page-meta:end-->"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(filepath.Join(root, "brand"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, "brand", "logo.svg"), []byte("<svg/>"), 0600); e != nil {
		t.Fatal(e)
	}
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", WebRoot: root, WebSurface: "storefront"}, backofficememory.New(listingFacetFixture(t)))
	for _, route := range []string{"/category/mobile", "/brand/apple", "/seller/nilz", "/category/mobile/brand/samsung", "/brand/apple/seller/exon", "/category/mobile/brand/apple/seller/nilz?color=orange", "/offers", "/search", "/brand/logo.svg"} {
		r := cacheRequest(h, route, "")
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", route, r.Code, r.Body.String())
		}
	}
	for path, want := range map[string]int{
		"/brand/does-not-exist": 404, "/seller/does-not-exist": 404, "/brand/hidden-brand": 404,
		"/category/mobile/brand/apple/brand/samsung": 404,
		"/category/mobile%2Fbrand%2Fapple":           404,
		"/brand/apple?brand=samsung":                 400,
		"/category/mobile?color=unknown":             400,
		"/category/charger?color=orange":             400,
		"/seller/commands":                           404,
	} {
		if got := cacheRequest(h, path, "").Code; got != want {
			t.Errorf("%s got %d want %d", path, got, want)
		}
	}
	for _, path := range []string{"/seller/auth/session", "/seller/workspace"} {
		r := cacheRequest(h, path, "")
		if r.Code == 200 || !strings.Contains(r.Header().Get("Cache-Control"), "no-store") {
			t.Fatal(path, r.Code, r.Header())
		}
	}
	alias := cacheRequest(h, "/brand/apple-old/seller/exon-old", "")
	if alias.Code != 301 || alias.Header().Get("Location") != "/brand/apple/seller/exon" {
		t.Fatal(alias.Code, alias.Header())
	}
	for name, slug := range map[string]string{"اپل": "apple", "سامسونگ": "samsung"} {
		legacy := cacheRequest(h, "/brand/"+url.PathEscape(name), "")
		if legacy.Code != 301 || legacy.Header().Get("Location") != "/brand/"+slug {
			t.Fatal("Persian brand alias", legacy.Code, legacy.Header())
		}
	}
	combo := cacheRequest(h, "/category/mobile/brand/apple?color=orange", "")
	if !strings.Contains(combo.Body.String(), "href=\"/category/mobile/brand/apple\"") || !strings.Contains(combo.Body.String(), "noindex,follow") {
		t.Fatal(combo.Body.String())
	}

	for _, query := range []string{"اپل", "apple", "apple-old"} {
		search, _ := listingRequest(t, h, "?q="+url.QueryEscape(query), 200)
		if search.Total != 1 || !strings.Contains(search.Products[0].Name, "آیفون") {
			t.Fatal(query, search.Products)
		}
		res := cacheRequest(h, "/storefront/suggestions?q="+url.QueryEscape(query), "")
		var suggestions []backoffice.Suggestion
		if err := json.Unmarshal(res.Body.Bytes(), &suggestions); err != nil || len(suggestions) == 0 ||
			suggestions[0].Kind != "brand" || suggestions[0].URL != "/brand/apple" {
			t.Fatal(query, res.Body.String(), err)
		}
	}

	q := "?category=mobile&brand=apple&seller=nilz&color=orange"
	data, res := listingRequest(t, h, q, 200)
	if data.Total != 1 || data.Category.Slug != "mobile" || len(data.SelectedBrands) != 1 || len(data.SelectedSellers) != 1 ||
		data.SelectedBrands[0].Slug != "apple" || data.SelectedSellers[0].Slug != "nilz" || data.SelectedAttributes["color"][0] != "نارنجی" ||
		data.Products[0].Price == nil || *data.Products[0].Price != 2200 || !strings.Contains(data.Products[0].URL, "offer=") ||
		data.PriceRange.Min == nil || *data.PriceRange.Min != 2200 {
		t.Fatalf("wrong scope, price, preselection, or PDP link: %+v", data)
	}
	_, legacy := listingRequest(t, h, "?brand=apple&category=mobile&seller=nilz&attr.color=%D9%86%D8%A7%D8%B1%D9%86%D8%AC%DB%8C", 200)
	if res.Header().Get("ETag") != legacy.Header().Get("ETag") {
		t.Fatal("old and new link returned different filters")
	}
	unavailable, _ := listingRequest(t, h, "?category=mobile&brand=apple&seller=exon&color=orange", 200)
	if unavailable.Total != 1 || unavailable.Products[0].Available || unavailable.Products[0].Price != nil {
		t.Fatal("used the other seller's stock or price", unavailable.Products)
	}
	for _, tail := range []string{"&in_stock=1", "&min_price=100", "&max_price=1900"} {
		seller := "exon"
		if tail == "&max_price=1900" {
			seller = "nilz"
		}
		empty, _ := listingRequest(t, h, "?category=mobile&brand=apple&seller="+seller+"&color=orange"+tail, 200)
		if empty.Total != 0 || len(empty.SelectedSellers) != 1 {
			t.Fatal(tail, empty.Total, empty.SelectedSellers)
		}
	}
	multi, _ := listingRequest(t, h, "?category=mobile&brand=samsung&brand=apple&color=orange&color=black&page_size=1", 200)
	if multi.Total != 2 || len(multi.Products) != 1 || len(multi.BrandOptions) != 2 {
		t.Fatal("OR, duplicate cards or facet pagination", multi.Total, multi.BrandOptions)
	}
}

func TestListingFacetPostgresProjectionAndAliases(t *testing.T) {
	repo, db := cachePostgres(t)
	ctx := context.Background()
	if e := repo.Update(ctx, func(w *backoffice.Workspace) error { *w = listingFacetFixture(t); return nil }); e != nil {
		t.Fatal(e)
	}
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", PublicCacheEnabled: true}, repo)
	workspace := func() (string, int64) {
		t.Helper()
		var xmin string
		var bytes int64
		if e := db.QueryRow(ctx, "SELECT s.xmin::text,pg_column_size(v.payload)::bigint FROM review_workspace_storage s JOIN review_workspace v USING(singleton) WHERE s.singleton").Scan(&xmin, &bytes); e != nil {
			t.Fatal(e)
		}
		return xmin, bytes
	}
	before, size := workspace()
	old, first := listingRequest(t, h, "?category=mobile&brand=apple&seller=nilz&color=orange", 200)
	_, same := listingRequest(t, h, "?category=mobile&brand=apple-old&seller=nilz&color=orange", 200)
	if old.Total != 1 || first.Header().Get("ETag") != same.Header().Get("ETag") {
		t.Fatal(old.Total)
	}
	after, sizeAgain := workspace()
	if before != after || size != sizeAgain {
		t.Fatal("read changed workspace", before, after, size, sizeAgain)
	}
	admin := login(t, h, "09000000001")
	slug := "apple-v2"
	productCall(t, h, "POST", "/backoffice/commands", admin, backoffice.Command{Action: "catalog.brand.update", Target: "facet-apple", Version: 1, IdempotencyKey: "plp-brand-rename", Catalog: &backoffice.CatalogInput{Name: "اپل آزمون", EnglishName: "Apple", Published: true, Slug: &slug}}, 204)
	renamed, _ := listingRequest(t, h, "?category=mobile&brand=apple&seller=nilz&color=orange", 200)
	if renamed.Total != 1 || renamed.SelectedBrands[0].Slug != slug {
		t.Fatal("alias or projection was stale", renamed.SelectedBrands)
	}
	persian := "برند-تازه"
	productCall(t, h, "POST", "/backoffice/commands", admin, backoffice.Command{Action: "catalog.brand.update", Target: "facet-apple", Version: 2, IdempotencyKey: "plp-brand-non-latin", Catalog: &backoffice.CatalogInput{Name: "اپل آزمون", EnglishName: "Apple", Published: true, Slug: &persian}}, 400)
	legacy, _ := listingRequest(t, h, "?brand="+url.QueryEscape("اپل"), 200)
	if legacy.SelectedBrands[0].Slug != slug {
		t.Fatal("Persian alias was lost after save")
	}
	taken := "samsung"
	productCall(t, h, "POST", "/backoffice/commands", admin, backoffice.Command{Action: "catalog.brand.update", Target: "facet-apple", Version: 2, IdempotencyKey: "plp-brand-collision", Catalog: &backoffice.CatalogInput{Name: "اپل آزمون", EnglishName: "Apple", Published: true, Slug: &taken}}, 409)
	storeSlug := "exon-v2"
	commerceHTTP(t, h, admin, "", "POST", "/backoffice/stores/save", backoffice.StoreInput{ID: "fast", Version: 0, Name: "اکسون", Active: true, Slug: &storeSlug}, "plp-store-rename", 200)
	s, _ := listingRequest(t, h, "?brand=apple&seller=exon", 200)
	if s.SelectedSellers[0].Slug != storeSlug {
		t.Fatal("store alias lost", s.SelectedSellers)
	}
	t.Logf("read-only PLP preserved workspace tuple and payload bytes (%d) and invalidated facet slugs after versioned updates", size)
}

// Opt-in preview bound only to loopback and seeded into the isolated test schema.
func TestListingFacetBrowserPreview(t *testing.T) {
	if os.Getenv("CHERRIVA_PLP_PREVIEW") != "1" {
		t.Skip("manual local PLP fixture")
	}
	repo, _ := cachePostgres(t)
	if e := repo.Update(context.Background(), func(w *backoffice.Workspace) error { *w = listingFacetFixture(t); return nil }); e != nil {
		t.Fatal(e)
	}
	for _, surface := range []struct{ name, port string }{{"storefront", "5201"}, {"backoffice", "8101"}} {
		root := filepath.Join("..", "..", "..", surface.name+"-web", "build")
		if _, e := os.Stat(filepath.Join(root, "index.html")); e != nil {
			t.Fatal(e)
		}
		l, e := net.Listen("tcp", "127.0.0.1:"+surface.port)
		if e != nil {
			t.Fatal(e)
		}
		srv := &http.Server{Handler: bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", WebRoot: root, WebSurface: surface.name, PublicCacheEnabled: true}, repo), ReadHeaderTimeout: 5 * time.Second}
		t.Cleanup(func() { _ = srv.Close() })
		go func() { _ = srv.Serve(l) }()
	}
	t.Log("PLP preview ready on 127.0.0.1:5201 and :8101 with isolated fictional data")
	time.Sleep(8 * time.Hour)
}
