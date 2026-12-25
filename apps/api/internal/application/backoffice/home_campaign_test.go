package backoffice

import (
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

func TestCampaignWindowLiveStockAndStoppedLink(t *testing.T) {
	now := time.Date(2026, 12, 14, 14, 0, 0, 0, time.UTC)
	start, end := now.Add(time.Hour), now.Add(2*time.Hour)
	config := HomeSectionConfig{Title: "انتخاب‌های هدفون", Kind: HomeProducts,
		Products: &HomeProductSource{Mode: "manual", ProductIDs: []string{"none", "ready"}, MoreURL: "/search?section=audio-picks", Limit: 5},
		Campaign: &HomeCampaign{StartsAt: &start, EndsAt: &end}}
	w := Workspace{
		goldAt:     now,
		Categories: []catalog.Category{{ID: "audio", Name: "هندزفری", Published: true}},
		Products: []catalog.Product{{ID: "ready", Name: "موجود", Status: "published", CategoryID: "audio", ImageID: "main-photo"},
			{ID: "none", Name: "ناموجود", Status: "published", CategoryID: "audio"}},
		Variants: []catalog.Variant{{ID: "ready", ProductID: "ready"}, {ID: "none", ProductID: "none"}},
		Offers: []catalog.Offer{{ID: "ready", ProductID: "ready", VariantID: "ready", StoreID: "seller", Stock: 1, Price: 1000},
			{ID: "none", ProductID: "none", VariantID: "none", StoreID: "seller", Stock: 0, Price: 1000}},
		Stores:    []store.Store{{ID: "seller", Active: true}},
		IconMedia: []catalog.IconMedia{{ID: "main-photo", Stored: true}},
		HomeSections: &HomeSectionsState{LayoutVersion: 1, Order: []string{"section"}, Items: []HomeSectionRecord{
			{ID: "section", Version: 1, Draft: config},
		}},
	}
	if err := applyHomeSection(&w, Command{Action: "home-section.publish", Target: "section", Value: "publish", Version: 1}, ""); err != nil {
		t.Fatal(err)
	}
	query := ListingQuery{Section: "audio-picks", Page: 1, PageSize: 24}
	for _, step := range []struct {
		at     time.Time
		status string
		count  int
	}{
		{now, "scheduled", 0}, {start, "active", 1}, {end, "ended", 0},
	} {
		w.goldAt = step.at
		got, err := BuildListing(w, query)
		if err != nil || got.CampaignStatus != step.status || got.Total != step.count {
			t.Fatalf("%s: %+v %v", step.status, got, err)
		}
		home := BuildHome(w)
		if home.Managed == nil || len(*home.Managed) != step.count {
			t.Fatalf("home outside campaign window or missing purchasable items: %+v", home.Managed)
		}
	}
	w.goldAt = start
	if err := applyHomeSection(&w, Command{Action: "home-section.publish", Target: "section", Value: "unpublish", Version: 2}, ""); err != nil {
		t.Fatal(err)
	}
	public := CatalogReadWorkspace(w)
	if row := publishedHomeCollection(public, query.Section); row == nil || row.Published != nil || row.Draft.Title != "" {
		t.Fatalf("stopped link did not persist privately: %+v", row)
	}
	if got, err := BuildListing(public, query); err != nil || got.CampaignStatus != "ended" {
		t.Fatalf("stopped link should display an end state: %+v %v", got, err)
	}
}

func TestPolicySummaryRequiresPublishedPage(t *testing.T) {
	b := commerce.Business{ShippingPolicy: "جزییات", ShippingSummary: "خلاصه", ReturnSummary: "پیش‌نویس"}
	b.PublishedPages = map[string]bool{"shipping": true, "returns": false}
	out := publicBusiness(b)
	if out.ShippingSummary != b.ShippingSummary || out.ReturnSummary != "" {
		t.Fatalf("published summary should match the policy screen: %+v", out)
	}
}
