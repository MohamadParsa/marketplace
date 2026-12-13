package backoffice

import (
	"fmt"
	"slices"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

func recommendationFixture() Workspace {
	w := Workspace{Categories: []catalog.Category{
		{ID: "mobile", Slug: "mobile", Name: "گوشی", Published: true},
		{ID: "cases", Slug: "back-cover", Name: "قاب", Published: true},
		{ID: "charger", Slug: "power-bank", Name: "پاوربانک", Published: true},
		{ID: "cable", Slug: "connector-cable", Name: "کابل", Published: true},
		{ID: "audio", Slug: "handsfree", Published: true},
		{ID: "buds", Slug: "bluetooth-handsfree", ParentID: "audio", Published: true},
		{ID: "headphone", Slug: "headphone", Published: true},
		{ID: "unrelated", Slug: "wall-clock", Published: true},
		{ID: "hidden", Slug: "hidden", Published: false},
	}, Stores: []store.Store{{ID: "enabled", Active: true}, {ID: "disabled"}}, Brands: []catalog.Brand{{ID: "visible-brand", Active: true}, {ID: "disabled-brand"}}}
	add := func(id, category string, price int64, stock int) {
		w.Products = append(w.Products, catalog.Product{ID: id, Name: id, CategoryID: category, Status: "published", BrandID: "visible-brand"})
		w.Variants = append(w.Variants, catalog.Variant{ID: id + "-v", ProductID: id})
		w.Offers = append(w.Offers, catalog.Offer{ID: id + "-o", ProductID: id, VariantID: id + "-v", StoreID: "enabled", Price: price, Stock: stock})
	}
	add("phone", "mobile", 90000, 1)
	w.Products[0].EnglishName = "Alpha S10 Pro"
	w.Products[0].Attributes = []catalog.AttributeValue{{AttributeID: "gsp-spec-61", Value: "USB Type-C"}}
	for i := 0; i < 12; i++ {
		add(fmt.Sprintf("phone-%02d", i), "mobile", int64(90000+i*100), 1)
	}
	add("soldout", "mobile", 10, 0)
	add("reserved", "mobile", 10, 1)
	w.Offers[len(w.Offers)-1].Reserved = 1
	add("noprice", "mobile", 0, 6)
	add("disabled-store", "mobile", 1000, 1)
	w.Offers[len(w.Offers)-1].StoreID = "disabled"
	add("disabled-brand", "mobile", 1000, 1)
	w.Products[len(w.Products)-1].BrandID = "disabled-brand"
	add("draft", "mobile", 1000, 1)
	w.Products[len(w.Products)-1].Status = "draft"
	add("inactive", "mobile", 1000, 1)
	off := false
	w.Products[len(w.Products)-1].Active = &off
	add("hidden-product", "hidden", 1000, 1)
	add("case-exact", "cases", 2000, 1)
	w.Products[len(w.Products)-1].Attributes = []catalog.AttributeValue{{AttributeID: "gsp-spec-118", Value: "Other model، Alpha S10 Pro"}}
	add("case-wrong", "cases", 1500, 1)
	w.Products[len(w.Products)-1].Attributes = []catalog.AttributeValue{{AttributeID: "gsp-spec-118", Value: "Alpha S10 Pro Max"}}
	add("case-unknown", "cases", 800, 1)
	add("powerbank", "charger", 2500, 1)
	add("cable-match", "cable", 500, 1)
	w.Products[len(w.Products)-1].Attributes = []catalog.AttributeValue{{AttributeID: "gsp-spec-291", Value: "USB Type-A به USB Type-C"}}
	add("cable-wrong", "cable", 400, 1)
	w.Products[len(w.Products)-1].Attributes = []catalog.AttributeValue{{AttributeID: "gsp-spec-291", Value: "USB Type-A به Lightning"}}
	add("bud", "buds", 4000, 1)
	add("bud-next", "buds", 4500, 1)
	add("headphone", "headphone", 5000, 1)
	add("clock", "unrelated", 7000, 1)
	return w
}

func TestProductRecommendationsOnlyShowPurchasableRelatedProducts(t *testing.T) {
	w := recommendationFixture()
	result, err := newRecommendationCatalog(w).productCards("phone")
	if err != nil || len(result) != 10 {
		t.Fatalf("product rail length %d: %v", len(result), err)
	}
	for i, card := range result {
		want := fmt.Sprintf("phone-%02d", i)
		if card.ID != want || !card.Available || card.Price == nil || *card.Price < 90000 {
			t.Fatalf("rank or availability mismatch at %d: %+v", i, card)
		}
	}
	w.Offers = slices.DeleteFunc(w.Offers, func(o catalog.Offer) bool { return o.ProductID == "phone-00" })
	result, err = newRecommendationCatalog(w).productCards("phone")
	if err != nil || len(result) != 10 || result[0].ID != "phone-01" {
		t.Fatalf("removed offer stayed recommended: %+v %v", result, err)
	}
	for i := range w.Products {
		p := &w.Products[i]
		if p.CategoryID == "mobile" && p.ID != "phone" && p.ID != "phone-01" {
			p.Status = "draft"
		}
	}
	result, _ = newRecommendationCatalog(w).productCards("phone")
	if len(result) != 0 {
		t.Fatal("sparse rail included irrelevant products", result)
	}
}

func TestCartRecommendationsPrioritizeVerifiedComplementsAndDiversify(t *testing.T) {
	r := newRecommendationCatalog(recommendationFixture())
	compact := r.cartCards([]string{"phone"}, []string{"phone-00", "powerbank"})
	if len(compact) != 5 || compact[0].ID != "case-exact" || compact[1].ID != "cable-match" {
		t.Fatalf("verified complements weren't prioritized: %+v", compact)
	}
	for _, card := range compact {
		if slices.Contains([]string{"phone", "phone-00", "powerbank", "case-wrong", "case-unknown", "cable-wrong"}, card.ID) {
			t.Fatalf("excluded or mismatched product offered: %+v", card)
		}
	}
	cart := r.cartCards([]string{"phone", "bud", "case-exact"}, nil)
	if !slices.ContainsFunc(cart, func(c CompactRecommendation) bool { return c.ID == "bud-next" }) {
		t.Fatalf("one device filled the slots: %+v", cart)
	}
	if slices.ContainsFunc(cart, func(c CompactRecommendation) bool {
		return c.ID == "case-wrong" || c.ID == "case-unknown" || c.ID == "case-exact"
	}) {
		t.Fatalf("other cart context bypassed model compatibility or cart exclusions: %+v", cart)
	}
	audio := r.cartCards([]string{"bud"}, nil)
	if len(audio) != 2 || audio[0].ID != "bud-next" || audio[1].ID != "headphone" {
		t.Fatalf("sibling fallback should only use related audio types: %+v", audio)
	}
}
