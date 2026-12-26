package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const schemaTestOrigin = "https://shop.example.test"

type seoTestGraph struct {
	Context string           `json:"@context"`
	Graph   []map[string]any `json:"@graph"`
}

var seoScriptPattern = regexp.MustCompile(`<script id="cherriva-structured-data" type="application/ld\+json">([^<]+)</script>`)

func readSEOSchema(t *testing.T, h http.Handler, path string, status int) (*seoTestGraph, string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = "untrusted.example.test"
	r.Header.Set("X-Forwarded-Host", "forwarded.example.test")
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, r)
	body := resp.Body.String()
	if resp.Code != status || strings.Contains(body, "untrusted.example.test") || strings.Contains(body, "forwarded.example.test") {
		t.Fatalf("%s: HTTP %d: %s", path, resp.Code, body)
	}
	if strings.HasPrefix(path, "/storefront/") {
		var wrap struct {
			Structured *seoTestGraph `json:"structured_data"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &wrap); err != nil {
			t.Fatal(err)
		}
		return wrap.Structured, body
	}
	if !strings.Contains(body, `id="cherriva-structured-data"`) {
		return nil, body
	}
	m := seoScriptPattern.FindAllStringSubmatch(body, -1)
	if len(m) != 1 {
		t.Fatalf("%s: expected one safe JSON-LD script, got %d: %s", path, len(m), body)
	}
	var out seoTestGraph
	if err := json.Unmarshal([]byte(m[0][1]), &out); err != nil {
		t.Fatal(err)
	}
	if out.Context != "https://schema.org" {
		t.Fatal(out)
	}
	return &out, body
}

func TestInitialHTMLIndexingUsesCanonicalProductionRoutes(t *testing.T) {
	root := t.TempDir()
	template, err := os.ReadFile(filepath.Join("..", "..", "..", "storefront-web", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), template, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Environment: "production", WebRoot: root, WebSurface: "storefront", StorefrontPublicBaseURL: schemaTestOrigin}
	fixture := listingFacetFixture(t)
	if fixture.Commerce == nil {
		fixture.Commerce = &commerce.State{}
	}
	fixture.Commerce.Settings.Business.About = "فروشگاه آزمایشی چریوا و راهنمای خرید کالا."
	fixture.Commerce.Settings.Business.Privacy = "پیش‌نویس حریم خصوصی"
	fixture.Commerce.Settings.Business.PublishedPages = map[string]bool{"about": true}
	repo := backofficememory.New(fixture)
	production := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	cfg.Environment = "test"
	review := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)

	for _, tc := range []struct {
		path, origin string
		handler      http.Handler
		status       int
		index        bool
	}{
		{"/", schemaTestOrigin, production, 200, true},
		{"/category/mobile", schemaTestOrigin, production, 200, true},
		{"/category/mobile?page=9000", schemaTestOrigin, production, 200, false},
		{"/category/mobile?page=2&page_size=1", schemaTestOrigin, production, 200, false},
		{"/category/mobile?in_stock=1", schemaTestOrigin, production, 200, false},
		{"/category/mobile?sort=price-asc", schemaTestOrigin, production, 200, false},
		{"/category/mobile/brand/apple", schemaTestOrigin, production, 200, false},
		{"/category/not-present", schemaTestOrigin, production, 404, false},
		{"/search", schemaTestOrigin, production, 200, false},
		{"/cart", schemaTestOrigin, production, 200, false},
		{"/login", schemaTestOrigin, production, 200, false},
		{"/checkout/payment-result/1000", schemaTestOrigin, production, 200, false},
		{"/account/orders/1000", schemaTestOrigin, production, 200, false},
		{"/this-path-does-not-exist", schemaTestOrigin, production, 404, false},
		{"/info/about", schemaTestOrigin, production, 200, true},
		{"/info/privacy", schemaTestOrigin, production, 404, false},
		{"/product/mobile", schemaTestOrigin, production, 200, true},
		{"/", "https://preview.example.test", production, 200, false},
		{"/category/mobile", "https://preview.example.test", production, 200, false},
		{"/", schemaTestOrigin, review, 200, false},
		{"/category/mobile", schemaTestOrigin, review, 200, false},
	} {
		t.Run(tc.origin+tc.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.origin+tc.path, nil)
			request.Header.Set("X-Forwarded-Host", "shop.example.test")
			response := httptest.NewRecorder()
			tc.handler.ServeHTTP(response, request)
			body := response.Body.String()
			if response.Code != tc.status || strings.Count(body, `name="robots"`) != 1 ||
				strings.Contains(body, `content="index, follow"`) != tc.index ||
				strings.Contains(body, "noindex") == tc.index {
				t.Fatalf("unexpected HTTP status or robots directive: %d %s", response.Code, body)
			}
			if tc.index && !strings.Contains(body, `rel="canonical" href="`+schemaTestOrigin+tc.path+`"`) {
				t.Fatalf("absolute canonical URL missing: %s", body)
			}
			if tc.index || tc.status == 404 {
				if !strings.Contains(body, `<main class="sf-initial">`) || !strings.Contains(body, "<h1>") {
					t.Fatalf("readable initial HTML missing: %s", body)
				}
			}
			if tc.index && (!strings.Contains(body, `property="og:title"`) ||
				!strings.Contains(body, `property="og:url" content="`+schemaTestOrigin+tc.path+`"`)) {
				t.Fatal("canonical social metadata missing")
			}
			if tc.index && tc.path == "/category/mobile" && !strings.Contains(body, `href="/product/mobile"`) {
				t.Fatal("category links missing from initial HTML")
			}
		})
	}
	_, productMap := readSEOSchema(t, production, "/sitemap.xml", 200)
	_, pageMap := readSEOSchema(t, production, "/sitemap-pages.xml", 200)
	_, robots := readSEOSchema(t, production, "/robots.txt", 200)
	if !strings.Contains(productMap, schemaTestOrigin+"/product/mobile") || strings.Contains(productMap, "/category/") ||
		!strings.Contains(pageMap, "<loc>"+schemaTestOrigin+"/</loc>") ||
		!strings.Contains(pageMap, schemaTestOrigin+"/category/mobile") || !strings.Contains(pageMap, schemaTestOrigin+"/info/about") ||
		strings.Contains(pageMap, "/product/") || strings.Contains(pageMap, "/info/privacy") ||
		!strings.Contains(robots, "Sitemap: "+schemaTestOrigin+"/sitemap-pages.xml") {
		t.Fatalf("unexpected discovery routes: %s %s %s", productMap, pageMap, robots)
	}
}

func schemaType(g *seoTestGraph, kind string) map[string]any {
	if g != nil {
		for _, node := range g.Graph {
			if node["@type"] == kind {
				return node
			}
		}
	}
	return nil
}

func TestStorefrontStructuredDataHTMLAPIParityAndVisibility(t *testing.T) {
	root := t.TempDir()
	template := `<!doctype html><html><head><meta name="robots" content="noindex,nofollow"><!--cherriva-page-meta:start--><title>Home</title><!--cherriva-page-meta:end--></head><body></body></html>`
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(template), 0600); err != nil {
		t.Fatal(err)
	}
	w := listingFacetFixture(t)
	w.Products[0].Name = "آیفون </script><script>window.injected=true</script>"
	repo := backofficememory.New(w)
	cfg := config.Config{Environment: "production", WebRoot: root, WebSurface: "storefront", StorefrontPublicBaseURL: schemaTestOrigin}
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)

	for _, tc := range []struct {
		page, api, node string
	}{
		{"/", "/storefront/home", "Organization"},
		{"/category/mobile", "/storefront/catalog?category=mobile", "CollectionPage"},
		{"/category/mobile?page=2&page_size=1", "/storefront/catalog?category=mobile&page=2&page_size=1", "CollectionPage"},
		{"/brand/apple/seller/nilz", "/storefront/catalog?brand=apple&seller=nilz", "CollectionPage"},
		{"/category/mobile/brand/apple", "/storefront/catalog?category=mobile&brand=apple", "CollectionPage"},
		{"/product/mobile", "/storefront/products/mobile", "Product"},
	} {
		t.Run(tc.page, func(t *testing.T) {
			first, html := readSEOSchema(t, h, tc.page, 200)
			api, _ := readSEOSchema(t, h, tc.api, 200)
			if schemaType(first, tc.node) == nil || !reflect.DeepEqual(first, api) || strings.Contains(html, "<script>window.injected") {
				t.Fatalf("mismatch between HTML and navigation response: %#v %#v", first, api)
			}
		})
	}

	home, html := readSEOSchema(t, h, "/", 200)
	org := schemaType(home, "Organization")
	if org["url"] != schemaTestOrigin+"/" || org["logo"] != schemaTestOrigin+"/brand/open-c-main-symbol.svg" ||
		org["telephone"] != nil || schemaType(home, "WebSite") == nil || schemaType(home, "BreadcrumbList") != nil ||
		!strings.Contains(html, "noindex,nofollow") {
		t.Fatal(home, html)
	}
	plp, html := readSEOSchema(t, h, "/category/mobile?page=2&page_size=1", 200)
	collection := schemaType(plp, "CollectionPage")
	items := collection["mainEntity"].(map[string]any)["itemListElement"].([]any)
	crumbs := schemaType(plp, "BreadcrumbList")["itemListElement"].([]any)
	if collection["url"] != schemaTestOrigin+"/category/mobile?page=2" || len(items) != 1 || len(crumbs) != 3 ||
		!strings.Contains(html, `href="/category/mobile?page=2"`) {
		t.Fatal(plp, html)
	}
	if url := items[0].(map[string]any)["url"].(string); !strings.HasPrefix(url, schemaTestOrigin+"/product/") || strings.Contains(url, "?") {
		t.Fatal(url)
	}

	pdp, _ := readSEOSchema(t, h, "/product/mobile", 200)
	product := schemaType(pdp, "Product")
	brand, ok := product["brand"].(map[string]any)
	if !ok || brand["name"] != "اپل" || brand["identifier"] != "apple" ||
		brand["url"] != schemaTestOrigin+"/brand/apple" || brand["@id"] != schemaTestOrigin+"/brand/apple#brand" {
		t.Fatal(product)
	}
	brandPLP, _ := readSEOSchema(t, h, "/category/mobile/brand/apple", 200)
	if !reflect.DeepEqual(schemaType(brandPLP, "CollectionPage")["about"], brand) {
		t.Fatal(brandPLP)
	}
	offer, ok := product["offers"].(map[string]any)
	if !ok || offer["priceCurrency"] != "IRR" || offer["price"] != float64(w.Offers[0].Price) ||
		offer["availability"] != "https://schema.org/InStock" || !strings.HasPrefix(offer["url"].(string), schemaTestOrigin+"/product/mobile?") {
		t.Fatal(product)
	}
	if product["aggregateRating"] != nil || product["gtin"] != nil || product["url"] != schemaTestOrigin+"/product/mobile" {
		t.Fatal(product)
	}
	noStock, _ := readSEOSchema(t, h, "/product/unavailable", 200)
	if product := schemaType(noStock, "Product"); product == nil || product["offers"] != nil {
		t.Fatal(noStock)
	}
	for path, status := range map[string]int{
		"/category/mobile?min_price=1": 200, "/offers": 200, "/search": 200,
		"/category/not-present": 404, "/product/draft": 404, "/cart": 200,
	} {
		if g, _ := readSEOSchema(t, h, path, status); g != nil {
			t.Fatalf("unexpected structured data on %s: %v", path, g)
		}
	}

	if err := repo.Update(context.Background(), func(state *backoffice.Workspace) error {
		if state.Commerce == nil {
			state.Commerce = &commerce.State{}
		}
		state.Commerce.PurchasePolicy = &commerce.PurchasePolicy{Mode: "closed"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	closed, _ := readSEOSchema(t, h, "/product/mobile", 200)
	if product := schemaType(closed, "Product"); product == nil || product["offers"] != nil {
		t.Fatal(closed)
	}

	cfg.Environment = "test"
	cfg.StorefrontPublicBaseURL = "http://localhost:5197"
	review := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	g, html := readSEOSchema(t, review, "/product/mobile", 200)
	if g == nil || !strings.Contains(html, `content="noindex, nofollow"`) {
		t.Fatal(g, html)
	}
	cfg.Environment = "production"
	cfg.StorefrontPublicBaseURL = "https://shop.example.test/an-invalid-origin-path"
	invalid := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	if g, _ := readSEOSchema(t, invalid, "/product/mobile", 200); g != nil {
		t.Fatal("configured origin with a path was accepted", g)
	}
}
