package backoffice

import (
	"slices"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestBrandSlugRolloutPreservesAliasesAndRejectsConflicts(t *testing.T) {
	brands := []catalog.Brand{
		{ID: "original", Name: "فیلیپس", Active: true, Version: 1},
		{ID: "second", Name: "Second brand", Slug: "second", SlugAliases: []string{"second-old"}},
	}
	legacy := legacyBrandFacetIndex(Workspace{Brands: brands}).byID["original"].Slug
	plan := PlanBrandSlugEdits(brands)
	if plan[0].Slug != "philips" || plan[1].Slug != "second" {
		t.Fatal(plan)
	}
	out, report, err := ApplyBrandSlugEdits(brands, plan)
	if err != nil || report.Changed != 1 || out[0].Version != 2 || !slices.Contains(out[0].SlugAliases, legacy) {
		t.Fatalf("plan failed to preserve old slug %q: %v %v %v", legacy, out, report, err)
	}
	index := brandFacetIndex(Workspace{Brands: out})
	for _, slug := range []string{"فیلیپس", legacy, "philips"} {
		if index.bySlug[slug] != "original" {
			t.Fatalf("missing compatibility for %q", slug)
		}
	}
	plan[0].Slug = "second-old"
	if _, _, err := ApplyBrandSlugEdits(brands, plan); err == nil || brands[0].Slug != "" {
		t.Fatal("conflicting alias was allowed")
	}
}
