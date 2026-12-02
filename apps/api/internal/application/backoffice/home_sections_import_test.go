package backoffice

import (
	"reflect"
	"testing"
)

func TestImportLegacyHomeSectionsPreservesLiveTemplateOrder(t *testing.T) {
	w := Workspace{}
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
