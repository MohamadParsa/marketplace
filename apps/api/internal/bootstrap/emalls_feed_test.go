package bootstrap_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestEmallsFeedHTTPContract(t *testing.T) {
	w := listingFacetFixture(t)
	mobile := w.Products[0]
	mobile.PublicCode, mobile.ImageID = "chr-5555", "home-photo"
	var galaxy catalog.Product
	for _, p := range w.Products {
		if p.ID == "facet-galaxy" {
			galaxy = p
			galaxy.ImageID = ""
		}
	}
	w.Products = []catalog.Product{
		mobile, galaxy,
		{ID: "emalls-out", Name: "کالای ناموجود", CategoryID: "mobile", Status: "published", ImageID: "home-photo"},
		{ID: "emalls-no-photo", Name: "کالای بدون تصویر", CategoryID: "mobile", Status: "published"},
		{ID: "emalls-excluded", Name: "کالای پنهان", CategoryID: "mobile", Status: "published", ImageID: "home-photo", Content: &catalog.ProductContent{NoIndex: true}},
		{ID: "emalls-draft", Name: "پیش‌نویس", CategoryID: "mobile", Status: "draft", ImageID: "home-photo"},
	}
	w.Categories[0].Bindings = append(w.Categories[0].Bindings, catalog.AttributeBinding{AttributeID: "warranty", Axis: true})
	w.Attributes = append(w.Attributes, catalog.AttributeDefinition{ID: "warranty", Name: "گارانتی", Kind: "enum",
		Options: []string{"ضمانت شرکت آزمایشی"}, Groups: []catalog.AttributeValueGroup{{ID: "group", Name: "گارانتی ۱۲ ماهه", Values: []string{"ضمانت شرکت آزمایشی"}, Active: true}}})
	w.IconMedia = append(w.IconMedia, catalog.IconMedia{ID: "emalls-variant-photo", Stored: true})
	for i := range w.Variants {
		switch v := &w.Variants[i]; v.ID {
		case "facet-iphone-orange":
			v.Values = append(v.Values, catalog.AttributeValue{AttributeID: "warranty", Value: "ضمانت شرکت آزمایشی"})
		case "facet-galaxy-black":
			v.ImageID = "emalls-variant-photo"
		}
	}
	for i := range w.Offers {
		if o := &w.Offers[i]; o.ProductID == mobile.ID {
			o.Stock = 0
			if o.ID == "facet-nilz-orange" {
				o.Price, o.RegularPrice, o.Stock = 8000000, 10000000, 2
			}
		}
	}
	cfg := config.Config{Environment: "production", WebRoot: t.TempDir(), WebSurface: "storefront", StorefrontPublicBaseURL: schemaTestOrigin}
	handler := bootstrap.NewHTTPHandlerWithRepository(cfg, backofficememory.New(w))
	const path = "/emalls/feed/products"
	type row struct {
		Title       string `json:"title"`
		ID          string `json:"id"`
		Price       *int64 `json:"price"`
		OldPrice    *int64 `json:"old_price"`
		Category    string `json:"category"`
		Image       string `json:"image"`
		Color       string `json:"color"`
		Guarantee   string `json:"guarantee"`
		IsAvailable *bool  `json:"is_available"`
		URL         string `json:"url"`
	}
	type feed struct {
		Success     bool  `json:"success"`
		TotalItems  int   `json:"total_items"`
		PagesCount  int   `json:"pages_count"`
		ItemPerPage int   `json:"item_per_page"`
		PageNum     int   `json:"page_num"`
		Products    []row `json:"products"`
	}
	read := func(h http.Handler, method, suffix string, status int) (*httptest.ResponseRecorder, feed) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, schemaTestOrigin+path+suffix, nil))
		if w.Code != status || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("%s %s => %d: %s", method, suffix, w.Code, w.Body)
		}
		var result feed
		if status == http.StatusOK {
			if strings.Contains(w.Body.String(), `\u0026utm_`) {
				t.Fatal("a copied URL should contain literal query separators")
			}
			decoder := json.NewDecoder(w.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&result); err != nil {
				t.Fatal(err)
			}
		}
		return w, result
	}
	_, all := read(handler, http.MethodGet, "", 200)
	if !all.Success || all.TotalItems != 3 || all.PagesCount != 1 || all.ItemPerPage != 50 || all.PageNum != 1 || len(all.Products) != 3 {
		t.Fatalf("unexpected default page: %+v", all)
	}
	for page, product := range all.Products {
		_, result := read(handler, http.MethodPost, fmt.Sprintf("?page=%d&item_per_page=1", page+1), 200)
		if !result.Success || result.PagesCount != 3 || result.ItemPerPage != 1 || result.PageNum != page+1 ||
			len(result.Products) != 1 || result.Products[0].ID != product.ID {
			t.Fatalf("unexpected page: %+v", result)
		}
		link, err := url.Parse(product.URL)
		if err != nil {
			t.Fatal(err)
		}
		q := link.Query()
		if product.Title == "" || product.Category != "موبایل" || !strings.HasPrefix(product.Image, schemaTestOrigin+"/catalog/icons/") ||
			q.Get("utm_source") != "emalls" || q.Get("utm_medium") != "referral" || q.Get("utm_campaign") != "emalls_product_feed" ||
			link.Scheme+"://"+link.Host != schemaTestOrigin || product.Price == nil || product.IsAvailable == nil {
			t.Fatalf("unexpected product fields: %+v", product)
		}
		switch product.ID {
		case "chr-5555":
			if *product.Price != 800000 || product.OldPrice == nil || *product.OldPrice != 1000000 || !*product.IsAvailable ||
				product.Color != "نارنجی" || product.Guarantee != "گارانتی ۱۲ ماهه" {
				t.Fatalf("unexpected advertised offer: %+v", product)
			}
		case "facet-galaxy":
			if !strings.HasSuffix(product.Image, backoffice.PublicReference("m", "emalls-variant-photo")) || product.OldPrice != nil ||
				!*product.IsAvailable || product.Color != "مشکی" {
				t.Fatalf("incorrect variant-only image or availability: %+v", product)
			}
		case "emalls-out":
			if *product.IsAvailable || *product.Price != 0 || product.OldPrice != nil {
				t.Fatalf("out-of-stock product advertised an offer: %+v", product)
			}
		default:
			t.Fatalf("unexpected product in feed: %s", product.ID)
		}
	}

	_, beyond := read(handler, http.MethodGet, "?page=9223372036854775807&item_per_page=1", 200)
	if beyond.Products == nil || len(beyond.Products) != 0 || beyond.PagesCount != 3 {
		t.Fatalf("unexpected out-of-range response: %+v", beyond)
	}
	for _, query := range []string{"?page=0", "?page=x", "?page=1&page=2", "?item_per_page=501", "?item_per_page=-1", "?item_per_page=50&extra=1"} {
		read(handler, http.MethodGet, query, 400)
	}
	empty := bootstrap.NewHTTPHandlerWithRepository(cfg, backofficememory.New(backoffice.Workspace{}))
	_, response := read(empty, http.MethodGet, "", 200)
	if !response.Success || response.PagesCount != 0 || response.Products == nil || len(response.Products) != 0 {
		t.Fatalf("empty feed does not match the contract: %+v", response)
	}
}
