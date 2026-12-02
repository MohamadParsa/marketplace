package backoffice

import (
	"errors"
	"net/url"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

func TestManagedProductRailAndCollection(t *testing.T) {
	category := catalog.Category{ID: "mobile", Name: "موبایل", Published: true}
	w := Workspace{
		Categories: []catalog.Category{category, {ID: "child", ParentID: "mobile", Published: true}},
		IconMedia:  []catalog.IconMedia{{ID: "image", Stored: true}},
		Stores:     []store.Store{{ID: "store", Active: true}},
	}
	for _, row := range []struct {
		id, category, status string
		stock                int
	}{{"a", "mobile", "published", 1}, {"b", "mobile", "published", 2}, {"empty", "mobile", "published", 0}, {"hidden", "mobile", "draft", 2}, {"child", "child", "published", 1}} {
		w.Products = append(w.Products, catalog.Product{ID: row.id, CategoryID: row.category, Name: row.id, Status: row.status, ImageID: "image"})
		w.Variants = append(w.Variants, catalog.Variant{ID: row.id, ProductID: row.id})
		w.Offers = append(w.Offers, catalog.Offer{ID: row.id, ProductID: row.id, VariantID: row.id, StoreID: "store", Stock: row.stock, Price: 500})
	}
	config := HomeSectionConfig{Kind: HomeProducts, Title: "منتخب", Description: "شرح", Products: &HomeProductSource{
		Mode: "manual", ProductIDs: []string{"empty", "hidden", "b", "a"}, Limit: 1, MoreURL: "/search?section=selected-items",
	}}
	rail := buildManagedProductRail(w, "section", config)
	if len(rail.Products) != 1 || rail.Products[0].ID != "b" || rail.Products[0].Price != 500 || rail.URL != config.Products.MoreURL {
		t.Fatalf("unexpected rail: %+v", rail)
	}
	w.HomeSections = &HomeSectionsState{Items: []HomeSectionRecord{{ID: "section", Published: &config, Draft: HomeSectionConfig{Title: "private draft"}}}}
	public := CatalogReadWorkspace(w)
	q, err := ParseListingQuery(url.Values{"section": {"selected-items"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := BuildListing(public, q)
	if err != nil || len(result.Products) < 2 || result.Total > 3 || result.Title != "منتخب" ||
		result.Products[len(result.Products)-2].ID != "b" || result.Products[len(result.Products)-1].ID != "a" {
		t.Fatalf("unexpected collection: %+v, %v", result, err)
	}
	w.HomeSections.Items[0].Published = nil
	if _, err := BuildListing(CatalogReadWorkspace(w), q); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unpublished collection was visible: %v", err)
	}
	config.Products = &HomeProductSource{Mode: "category", CategoryID: "mobile", Limit: 10, MoreURL: "/category/mobile"}
	rail = buildManagedProductRail(w, "category", config)
	if len(rail.Products) != 2 || rail.Products[0].ID != "a" || rail.Products[1].ID != "b" {
		t.Fatalf("category rail must match the exact PLP scope: %+v", rail)
	}
}
