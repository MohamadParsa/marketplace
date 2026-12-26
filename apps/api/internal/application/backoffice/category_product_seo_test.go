package backoffice

import (
	"reflect"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestSeedCategoryProductSEOOnlyFillsMissingTemplates(t *testing.T) {
	const title = "قیمت {product_name}"
	w := Workspace{
		Categories: []catalog.Category{
			{ID: "gsp-cat-1", Slug: "mobile", Version: 2},
			{ID: "custom", Slug: "custom", Version: 4, ProductSEOTemplate: &catalog.ProductSEOTemplate{Title: "عنوان دستی"}},
		},
		Products: []catalog.Product{{ID: "example", CategoryID: "gsp-cat-1", Version: 3}},
	}
	original := w.Products[0]
	seeds := []CategoryProductSEOSeed{
		{Slug: "mobile", GooshiShopCategoryID: 1, Template: catalog.ProductSEOTemplate{Title: title}},
		{Slug: "custom", Template: catalog.ProductSEOTemplate{Description: "نمونه"}},
	}
	added, err := SeedCategoryProductSEO(&w, seeds, time.Now())
	if err != nil || added != 1 || w.Categories[0].ProductSEOTemplate.Title != title || w.Categories[0].Version != 3 ||
		w.Categories[1].ProductSEOTemplate.Title != "عنوان دستی" || len(w.Audit) != 1 || !reflect.DeepEqual(original, w.Products[0]) {
		t.Fatalf("unexpected seed result: %d %v", added, err)
	}
	added, err = SeedCategoryProductSEO(&w, seeds, time.Now())
	if err != nil || added != 0 || len(w.Audit) != 1 {
		t.Fatalf("seed must be idempotent: %d %v", added, err)
	}
	if validProductSEOTemplate(catalog.ProductSEOTemplate{Title: "{invalid}"}) {
		t.Fatal("unknown placeholders must be rejected")
	}
}
