package bootstrap_test

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestTorobFeedStorefrontRoutes(t *testing.T) {
	cfg := config.Config{Environment: "production", WebRoot: t.TempDir(), WebSurface: "storefront", StorefrontPublicBaseURL: schemaTestOrigin}
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, backofficememory.New(listingFacetFixture(t)))
	for _, tc := range []struct {
		method string
		status int
	}{
		{http.MethodGet, http.StatusMethodNotAllowed}, {http.MethodPost, http.StatusUnauthorized},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, schemaTestOrigin+"/torob/feed/products", strings.NewReader(`{"page":1,"sort":"date_added_desc"}`))
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		if w.Code != tc.status || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("feed route returned %d for %s: %s", w.Code, tc.method, w.Body.String())
		}
	}
}

func TestIranMarketCatalogDiscoveryAndProductMetadata(t *testing.T) {
	w := listingFacetFixture(t)
	w.Products[0].Name = "گوشی \"آزمون\" <مدل>"
	w.Products[0].PublicCode = "chr-5555"
	w.Categories[0].Bindings = append(w.Categories[0].Bindings, catalog.AttributeBinding{AttributeID: "warranty", Axis: true, Position: 5})
	w.Attributes = append(w.Attributes, catalog.AttributeDefinition{ID: "warranty", Name: "گارانتی", Kind: "enum",
		Options: []string{"ضمانت شرکت آزمایشی"}, Groups: []catalog.AttributeValueGroup{{ID: "group", Name: "گارانتی ۱۲ ماهه", Values: []string{"ضمانت شرکت آزمایشی"}, Active: true}}})
	w.Variants[0].Values = append(w.Variants[0].Values, catalog.AttributeValue{AttributeID: "warranty", Value: "ضمانت شرکت آزمایشی"})
	w.Offers[0].Price, w.Offers[0].RegularPrice = 8000000, 10000000
	// Make the selected variant unambiguous in this fixture.
	for i := range w.Offers {
		if w.Offers[i].ProductID == "mobile" && w.Offers[i].VariantID != w.Variants[0].ID {
			w.Offers[i].Stock = 0
		}
	}
	w.Products = append(w.Products, catalog.Product{ID: "exclude-seo", Name: "کالای پنهان", CategoryID: "mobile", Status: "published", Content: &catalog.ProductContent{NoIndex: true}})
	for i := range 201 {
		w.Products = append(w.Products, catalog.Product{ID: fmt.Sprintf("archive-%03d", i), CategoryID: "mobile", Status: "published", Name: "کالا"})
	}
	root := t.TempDir()
	html := "<!doctype html><html><head><!--cherriva-page-meta:start--><!--cherriva-page-meta:end--></head><body></body></html>"
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(html), 0600); err != nil {
		t.Fatal(err)
	}
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "production", WebRoot: root, WebSurface: "storefront",
		StorefrontPublicBaseURL: schemaTestOrigin}, backofficememory.New(w))

	_, sitemap := readSEOSchema(t, h, "/sitemap.xml", 200)
	var doc struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []string `xml:"url>loc"`
	}
	if err := xml.Unmarshal([]byte(sitemap), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.URLs) <= 201 || !strings.Contains(sitemap, schemaTestOrigin+"/product/unavailable") ||
		!strings.Contains(sitemap, schemaTestOrigin+"/product/chr-5555") ||
		strings.Contains(sitemap, "/product/draft") || strings.Contains(sitemap, "/product/exclude-seo") {
		t.Fatal("incorrect sitemap product scope")
	}
	_, archive := readSEOSchema(t, h, "/products/archive", 200)
	if !strings.Contains(archive, "href=\"/products/archive?page=2\"") || strings.Contains(archive, "<script") {
		t.Fatal("archive needs a crawlable next page")
	}
	_, next := readSEOSchema(t, h, "/products/archive?page=2", 200)
	if !strings.Contains(next, "href=\"/product/chr-5555\"") || !strings.Contains(next, "&lt;مدل&gt;") {
		t.Fatal("archive omitted trailing products or failed to escape text")
	}
	readSEOSchema(t, h, "/products/archive?page=99999999", 404)
	_, robots := readSEOSchema(t, h, "/robots.txt", 200)
	if !strings.Contains(robots, "Sitemap: "+schemaTestOrigin+"/sitemap.xml") {
		t.Fatal(robots)
	}
	_, page := readSEOSchema(t, h, "/product/chr-5555", 200)
	for tag, value := range map[string]string{
		"product_title": "گوشی &#34;آزمون&#34; &lt;مدل&gt;", "product_id": "chr-5555",
		"product_price": "1000000", "product_off": "20", "product_available": "1",
		"product_category": "کالای دیجیتال,موبایل", "product_image": schemaTestOrigin + "/catalog/icons/" + backoffice.PublicReference("m", "home-photo"),
		"product_guarantee": "گارانتی ۱۲ ماهه",
	} {
		if !strings.Contains(page, "<meta property=\""+tag+"\" content=\""+value+"\">") {
			t.Errorf("missing metadata %s with value %s", tag, value)
		}
	}
	_, unavailable := readSEOSchema(t, h, "/product/unavailable", 200)
	if !strings.Contains(unavailable, "<meta property=\"product_available\" content=\"0\">") ||
		!strings.Contains(unavailable, "<meta property=\"product_price\" content=\"\">") {
		t.Fatal("unavailable product metadata advertises a price or stock")
	}
	_, noIndex := readSEOSchema(t, h, "/product/exclude-seo", 200)
	if strings.Contains(noIndex, "property=\"product_id\"") {
		t.Fatal("indexing exclusion ignored on product page")
	}

	t.Run("marketplace redirects with appended tracking parameters", func(t *testing.T) {
		for _, source := range []string{"iranmarket", "torob", "emalls"} {
			t.Run(source, func(t *testing.T) {
				tracking := "?utm_campaign=" + source + "_product_feed&utm_medium=referral&utm_source=" + source +
					"&utm_source=" + source + "&utm_medium=product_link&utm_campaign=customer_redirect&utm_id=chr-5555"
				if source == "torob" {
					tracking += "&variant=" + url.QueryEscape(backoffice.PublicReference("v", w.Variants[0].ID))
				}
				for _, separator := range []string{"&", `\u0026`, "%5Cu0026"} {
					query := strings.ReplaceAll(tracking, "&", separator)
					page := "/product/chr-5555" + query
					if separator != "&" {
						redirect := httptest.NewRecorder()
						h.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, page, nil))
						target, err := url.Parse(redirect.Header().Get("Location"))
						expected, _ := url.ParseQuery(strings.TrimPrefix(tracking, "?"))
						if redirect.Code != http.StatusMovedPermanently || err != nil ||
							target.Path != "/product/chr-5555" || target.Query().Encode() != expected.Encode() {
							t.Fatalf("copied feed URL redirect: %d %v %v", redirect.Code, target, err)
						}
						page = target.RequestURI()
					}
					_, detail := readSEOSchema(t, h, page, 200)
					if !strings.Contains(detail, `rel="canonical" href="`+schemaTestOrigin+`/product/chr-5555"`) {
						t.Fatal("campaign parameters changed the canonical product URL")
					}
					readSEOSchema(t, h, "/storefront/products/chr-5555"+query, 200)
					readSEOSchema(t, h, "/product/chr-5555"+query+separator+"group=1"+separator+"group=1", 400)
				}
			})
		}
	})

	t.Run("JSON feed", func(t *testing.T) {
		type row struct {
			Title        string `json:"title"`
			Price        *int64 `json:"price"`
			ProductID    string `json:"product_id"`
			PageURL      string `json:"page_url"`
			Availability *int   `json:"availability"`
			Off          *int   `json:"off"`
			Image        string `json:"image"`
			Category     string `json:"category"`
			Guarantee    string `json:"guarantee"`
		}
		feedPath := "/iranmarket/feed/products"
		products := make(map[string]row)
		for i := 1; i <= 2; i++ {
			path := feedPath
			if i > 1 {
				path += "?page=" + fmt.Sprint(i)
			}
			response := cacheRequest(h, path, "")
			if response.Code != 200 || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("page %d: %d %s", i, response.Code, response.Body.String())
			}
			if strings.Contains(response.Body.String(), `\u0026utm_`) {
				t.Fatal("a copied IranMarket URL should contain literal query separators")
			}
			legacy := cacheRequest(h, "/storefront/catalog/feed/"+fmt.Sprint(i), "")
			if legacy.Code != response.Code || legacy.Body.String() != response.Body.String() {
				t.Fatalf("the previous IranMarket URL differs at page %d", i)
			}
			var feed struct {
				TotalPagesCount int   `json:"total_pages_count"`
				Products        []row `json:"products"`
			}
			decoder := json.NewDecoder(response.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&feed); err != nil {
				t.Fatal(err)
			}
			wantRows := min(200, len(doc.URLs)-(i-1)*200)
			if feed.TotalPagesCount != 2 || len(feed.Products) != wantRows {
				t.Fatalf("page %d: got %d pages and %d rows, want 2 pages and %d rows", i, feed.TotalPagesCount, len(feed.Products), wantRows)
			}
			for j, product := range feed.Products {
				link, err := url.Parse(product.PageURL)
				if err != nil {
					t.Fatal(err)
				}
				params := link.Query()
				if params.Get("utm_source") != "iranmarket" || params.Get("utm_medium") != "referral" ||
					params.Get("utm_campaign") != "iranmarket_product_feed" || len(params) != 3 {
					t.Fatalf("page %d, row %d: incorrect IranMarket tracking: %s", i, j, product.PageURL)
				}
				link.RawQuery = ""
				if link.String() != doc.URLs[(i-1)*200+j] {
					t.Fatalf("page %d, row %d: incorrect URL or order: %s", i, j, product.PageURL)
				}
				products[product.ProductID] = product
			}
		}
		mobile := products["chr-5555"]
		if mobile.Title != w.Products[0].Name || mobile.Price == nil || *mobile.Price != 1000000 ||
			mobile.Availability == nil || *mobile.Availability != 1 || mobile.Off == nil || *mobile.Off != 20 ||
			mobile.Image != schemaTestOrigin+"/catalog/icons/"+backoffice.PublicReference("m", "home-photo") ||
			mobile.Category != "کالای دیجیتال,موبایل" || mobile.Guarantee != "گارانتی ۱۲ ماهه" {
			t.Fatalf("feed fields disagree with the product page: %+v", mobile)
		}
		unavailable := products["unavailable"]
		if unavailable.Price != nil || unavailable.Availability == nil || *unavailable.Availability != 0 || unavailable.Off == nil || *unavailable.Off != 0 {
			t.Fatalf("unavailable product advertises price, stock or discount: %+v", unavailable)
		}
		for query, status := range map[string]int{"page=1": 200, "page=0": 400, "page=01": 400, "page=invalid": 400,
			"page=1&page=2": 400, "page=1&unknown=2": 400, "page=3": 404} {
			readSEOSchema(t, h, feedPath+"?"+query, status)
		}
		readSEOSchema(t, h, "/storefront/catalog/feed/1?page=2", 400)
	})
}

func TestEmptyProductFeed(t *testing.T) {
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "production", WebSurface: "storefront",
		StorefrontPublicBaseURL: schemaTestOrigin}, backofficememory.New(backoffice.Workspace{}))
	const feedPath = "/storefront/catalog/feed/"
	_, body := readSEOSchema(t, h, feedPath+"1", 200)
	if strings.TrimSpace(body) != `{"total_pages_count":0,"products":[]}` {
		t.Fatal(body)
	}
	readSEOSchema(t, h, feedPath+"2", 404)
}

func TestTorobFeedAliasIsDirectAndKeepsStorefrontCanonical(t *testing.T) {
	root := t.TempDir()
	cfg := config.Config{Environment: "production", WebRoot: root, WebSurface: "storefront",
		StorefrontPublicBaseURL: "https://www.shop.example", StorefrontVitrineMainHosts: "www.shop.example,shop.example"}
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, backofficememory.New(listingFacetFixture(t)))
	for _, tc := range []struct {
		method, address string
		status          int
		location        string
	}{
		{http.MethodGet, "https://shop.example/torob/feed/products", http.StatusMethodNotAllowed, ""},
		{http.MethodPost, "https://shop.example/torob/feed/products", http.StatusUnauthorized, ""},
		{http.MethodPost, "https://www.shop.example/torob/feed/products", http.StatusUnauthorized, ""},
		{http.MethodGet, "https://shop.example/category/mobile?q=demo", http.StatusFound, "https://www.shop.example/category/mobile?q=demo"},
		{http.MethodGet, "https://shop.example/iranmarket/feed/products?page=2", http.StatusFound, "https://www.shop.example/iranmarket/feed/products?page=2"},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, tc.address, nil)
		h.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Location") != tc.location {
			t.Fatalf("%s %s => %d %q", tc.method, tc.address, w.Code, w.Header().Get("Location"))
		}
	}
}
