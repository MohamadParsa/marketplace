package backoffice

import (
	"reflect"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
)

func TestImportLegacyHomeSectionsPreservesLiveTemplateOrder(t *testing.T) {
	w := Workspace{Banners: []content.Banner{{Published: &content.PublishedBanner{
		Config: content.BannerConfig{Placement: "promo", Enabled: true, DesktopID: "desktop", MobileID: "mobile", Link: "/search"},
	}}}}
	if !ImportLegacyHomeSections(&w) {
		t.Fatal("unconfigured home did not import")
	}
	managed := BuildHome(CatalogReadWorkspace(w)).Managed
	if managed == nil {
		t.Fatal("imported layout missing")
	}
	var sources []string
	for _, row := range *managed {
		if row.Title == "" || row.Description == "" {
			t.Fatalf("imported metadata missing: %+v", row)
		}
		sources = append(sources, row.LegacySource)
	}
	expected := []string{"hero", "categories", "special", "mobile", "promos", "earbuds", "power-bank", "smartwatch"}
	if !reflect.DeepEqual(sources, expected) {
		t.Fatalf("unexpected order: %v", sources)
	}
	if ImportLegacyHomeSections(&w) || len(w.HomeSections.Items) != len(expected) {
		t.Fatal("a second import changed the configured home")
	}
	w.HomeSections.Order = []string{}
	if ImportLegacyHomeSections(&w) {
		t.Fatal("an intentionally empty layout was overwritten")
	}
}

func TestImportLegacyHomeSectionsOmitsUnusedPromos(t *testing.T) {
	w := Workspace{}
	ImportLegacyHomeSections(&w)
	for _, row := range w.HomeSections.Items {
		if row.Published.LegacySource == "promos" {
			t.Fatal("added an empty promotion section to a storefront without promotions")
		}
	}
}
