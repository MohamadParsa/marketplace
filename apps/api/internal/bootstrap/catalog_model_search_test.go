package bootstrap_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestModelSearchRanksExactModelAndSharesSuggestionOrder(t *testing.T) {
	w := homeFixture(t)
	w.Brands = append(w.Brands, catalog.Brand{ID: "qcy", Name: "کیو سی وای", EnglishName: "QCY", Active: true})
	models := []struct{ id, name, english, sku string }{
		{"z-exact", "هندزفری کیو سی وای مدل T13 ANC", "QCY T13 ANC Bluetooth Earbuds", "QCY-T13-ANC-A"},
		{"a-gen2", "هندزفری کیو سی وای مدل T13 ANC 2", "QCY T13 ANC 2", "QCY-T13-ANC-2"},
		{"a-compact-gen2", "هندزفری کیو سی وای مدل T13 ANC2", "QCY T13 ANC2", "QCY-T13-ANC2"},
		{"a-pro", "هندزفری کیو سی وای مدل T13 ANC Pro", "QCY T13 ANC Pro", "QCY-T13-ANC-PRO"},
		{"a-case", "کاور هندزفری کیو سی وای مدل T13 ANC", "Case for QCY T13 ANC", "QCY-CASE-13"},
		{"a-protector", "محافظ هندزفری کیو سی وای مدل T13 ANC2", "Cover for QCY T13 ANC2", "QCY-CASE-132"},
		{"a-t12", "هندزفری کیو سی وای مدل T12 ANC", "QCY T12 ANC", "QCY-T12-ANC"},
		{"a-t13", "هندزفری کیو سی وای مدل T13", "QCY T13", "QCY-T13"},
		{"a-t17", "هندزفری کیو سی وای مدل T17", "QCY T17", "QCY-T17"},
		{"a-ht05", "هندزفری کیو سی وای مدل HT05", "QCY HT05", "QCY-HT05"},
		{"z-missing", "هندزفری کیو سی وای مدل T20 ANC", "QCY T20 ANC", "QCY-T20-ANC"},
		{"a-t20-plus", "هندزفری کیو سی وای مدل T20 ANC Plus", "QCY T20 ANC Plus", "QCY-T20-ANC-P"},
	}
	for i, model := range models {
		category := "earbuds"
		if model.id == "a-case" || model.id == "a-protector" {
			category = "power-bank"
		}
		w.Products = append(w.Products, catalog.Product{ID: model.id, Name: model.name, EnglishName: model.english, CategoryID: category, BrandID: "qcy", Status: "published", Version: 1})
		w.Variants = append(w.Variants, catalog.Variant{ID: model.id, ProductID: model.id, SKU: model.sku, Version: 1})
		if model.id != "z-missing" {
			w.Offers = append(w.Offers, catalog.Offer{ID: model.id, ProductID: model.id, VariantID: model.id, StoreID: "fast", Price: int64(2000 - i*100), Stock: 2, Version: 1})
		}
	}
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, backofficememory.New(w))
	list := func(query, filters string) backoffice.ListingResult {
		t.Helper()
		return readJSON[backoffice.ListingResult](t, productCall(t, h, http.MethodGet,
			"/storefront/catalog?q="+url.QueryEscape(query)+filters, "", nil, http.StatusOK).Body.Bytes())
	}
	suggest := func(query string) []backoffice.Suggestion {
		t.Helper()
		all := readJSON[[]backoffice.Suggestion](t, productCall(t, h, http.MethodGet,
			"/storefront/suggestions?q="+url.QueryEscape(query), "", nil, http.StatusOK).Body.Bytes())
		return slices.DeleteFunc(all, func(row backoffice.Suggestion) bool { return row.Kind != "product" })
	}

	for _, test := range []struct{ query, first string }{
		{"QCY T13 ANC", "z-exact"},
		{"كيو‌سي وای T۱۳ ANC", "z-exact"},
		{"QCY-T13-ANC-A", "z-exact"},
		{"QCY T13 ANC 2", "a-gen2"},
		{"QCY T13 ANC Pro", "a-pro"},
		{"QCY T٢٠ ANC", "z-missing"},
		{"هندزفريی HT05", "a-ht05"},
	} {
		t.Run(test.query, func(t *testing.T) {
			result, suggestions := list(test.query, ""), suggest(test.query)
			if len(result.Products) == 0 || result.Products[0].ID != backoffice.PublicReference("p", test.first) {
				t.Fatalf("wanted %s first, got %+v", test.first, result.Products)
			}
			if len(suggestions) != min(6, len(result.Products)) {
				t.Fatalf("suggestions: %+v", suggestions)
			}
			for i, suggestion := range suggestions {
				if product := result.Products[i]; suggestion.URL != product.URL || suggestion.Unavailable == product.Available {
					t.Fatalf("different order or status at %d: %+v, %+v", i, suggestion, product)
				}
			}
		})
	}
	exact := list("QCY T13 ANC", "")
	if exact.Total < 4 || exact.Products[0].ID != backoffice.PublicReference("p", "z-exact") ||
		exact.Products[1].ID == backoffice.PublicReference("p", "a-case") {
		t.Fatalf("wanted related models after exact: %+v", exact.Products)
	}
	if sorted := list("QCY T13 ANC", "&sort=price-asc"); sorted.Products[0].ID == backoffice.PublicReference("p", "z-exact") {
		t.Fatalf("explicit sort no longer takes precedence: %+v", sorted.Products)
	}
	if stocked := list("QCY T20 ANC", "&in_stock=1"); stocked.Total != 1 || stocked.Products[0].ID != backoffice.PublicReference("p", "a-t20-plus") {
		t.Fatalf("stock filter was lost: %+v", stocked.Products)
	}
	if result := list("XYZ 1401ZZ", ""); result.Total != 0 || len(suggest("XYZ 1401ZZ")) != 0 {
		t.Fatalf("unexpected match for unrelated text: %+v", result.Products)
	}
}
