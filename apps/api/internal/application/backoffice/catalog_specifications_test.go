package backoffice

import (
	"slices"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

func TestPublicCatalogSharesSpecificationQualityRules(t *testing.T) {
	color := catalog.AttributeDefinition{ID: "color", Name: "رنگ", Kind: "enum", Options: []string{"مشکی"}}
	alias := catalog.AttributeDefinition{ID: "gsp-spec-7", Name: "رنگ — 7", Kind: "text"}
	battery := catalog.AttributeDefinition{ID: "battery", Name: "ظرفیت باتری", Kind: "text", Unit: "میلی‌آمپر ساعت"}
	playback := catalog.AttributeDefinition{ID: "playback", Name: "زمان تقریبی پخش موسیقی", Kind: "enum", Options: []string{"زمان تقریبی پخش موسیقی", "۶ ساعت"}}
	playbackPlaceholder := catalog.AttributeValue{AttributeID: playback.ID, Value: playback.Name}
	raw := []catalog.AttributeValue{
		{AttributeID: alias.ID, Value: "سفید، مشکی"},
		{AttributeID: battery.ID, Value: "تا ۲۵۰۰ میلی آمپر ساعت"},
		playbackPlaceholder,
	}
	w := Workspace{
		Categories: []catalog.Category{{ID: "audio", Name: "هندزفری", Published: true, Bindings: []catalog.AttributeBinding{
			{AttributeID: color.ID, Axis: true, Filter: true},
			{AttributeID: alias.ID},
			{AttributeID: battery.ID, Card: true},
			{AttributeID: playback.ID, Card: true, Filter: true},
		}}},
		Attributes:      []catalog.AttributeDefinition{color, alias, battery, playback},
		Products:        []catalog.Product{{ID: "earbuds", CategoryID: "audio", Name: "آزمایش", Status: "published", Attributes: raw}},
		Variants:        []catalog.Variant{{ID: "black", ProductID: "earbuds", Values: []catalog.AttributeValue{{AttributeID: color.ID, Value: "مشکی"}}}},
		Offers:          []catalog.Offer{{ID: "offer", ProductID: "earbuds", VariantID: "black", StoreID: "seller", Stock: 1, Price: 1000}},
		Stores:          []store.Store{{ID: "seller", Active: true}},
		DisplaySettings: catalog.DisplaySettings{CardAttributeLimit: 3},
	}

	list, err := BuildListing(w, ListingQuery{CategoryID: "audio", Page: 1, PageSize: 24})
	if err != nil || len(list.Products) != 1 {
		t.Fatalf("listing: %+v %v", list, err)
	}
	if features := list.Products[0].Features; len(features) != 1 || features[0].AttributeID != battery.ID || features[0].Unit != "" {
		t.Fatalf("card should display the unit once: %+v", features)
	}
	if i := slices.IndexFunc(list.Filters, func(f ListingFilter) bool { return f.ID == playback.ID }); i < 0 || len(list.Filters[i].Options) != 0 {
		t.Fatalf("invalid value appears in filter: %+v", list.Filters[i])
	}
	detail, err := BuildProductDetail(w, "earbuds", "", "")
	if err != nil || len(detail.Specifications) != 2 || !slices.Equal(detail.Features, list.Products[0].Features) {
		t.Fatalf("PDP should retain genuine axis and battery values: %+v %v", detail.Specifications, err)
	}
	if !validContentAttributes(w, "audio", raw, raw) ||
		validContentAttributes(w, "audio", nil, []catalog.AttributeValue{playbackPlaceholder}) ||
		!validContentAttributes(w, "audio", raw, []catalog.AttributeValue{{AttributeID: playback.ID, Value: "۶ ساعت"}}) {
		t.Fatal("address legacy attributes without accepting new placeholders")
	}
}
