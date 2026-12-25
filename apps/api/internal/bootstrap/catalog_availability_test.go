package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestAvailabilityReportListingAndSelectionUseFreshOffers(t *testing.T) {
	repo, _ := cachePostgres(t)
	ctx := context.Background()
	cache := backoffice.NewPublicCache(&publicMemoryCache{values: map[string][]byte{}})
	h := bootstrap.NewHTTPHandlerWithPublicCache(config.Config{Environment: "test"}, repo, cache)
	admin := login(t, h, "09000000001")
	viewer := login(t, h, "09000000005")
	reportPath := "/backoffice/catalog/availability?category=mobile"
	productCall(t, h, http.MethodGet, reportPath, "", nil, http.StatusUnauthorized)
	productCall(t, h, http.MethodGet, reportPath, viewer, nil, http.StatusForbidden)
	productCall(t, h, http.MethodGet, "/backoffice/catalog/availability?page=0", admin, nil, http.StatusBadRequest)

	err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		config := backoffice.HomeSectionConfig{Kind: backoffice.HomeSlideshow, Banners: []backoffice.HomeBannerItem{
			{DesktopID: "m", MobileID: "mm", Link: "/category/mobile"},
			{DesktopID: "e", MobileID: "ee", Link: "/category/earbuds"},
		}}
		w.HomeSections = &backoffice.HomeSectionsState{LayoutVersion: 1, Order: []string{"test-hero"}, Items: []backoffice.HomeSectionRecord{{ID: "test-hero", Published: &config}}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	withReport := func(path string) backoffice.CatalogAvailabilityReport {
		t.Helper()
		res := productCall(t, h, http.MethodGet, path, admin, nil, http.StatusOK)
		var report backoffice.CatalogAvailabilityReport
		if err := json.Unmarshal(res.Body.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	listingPath := "/storefront/catalog?category=mobile&in_stock=1"
	selectionPath := "/storefront/products/mobile/selection"
	readListing := func(tag string, count int) (backoffice.ListingResult, string) {
		t.Helper()
		res := cacheRequest(h, listingPath, tag)
		var listing backoffice.ListingResult
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &listing) != nil || listing.Total != count {
			t.Fatalf("listing count wanted %d: %d %s", count, res.Code, res.Body.String())
		}
		return listing, res.Header().Get("ETag")
	}
	checkHero := func(want bool) {
		t.Helper()
		home, _ := homeHTTP(t, h, "")
		if home.Managed == nil || len(*home.Managed) != 1 {
			t.Fatalf("managed home missing %+v", home.Managed)
		}
		banners := (*home.Managed)[0].Banners
		if slices.ContainsFunc(banners, func(b backoffice.PublicHomeBanner) bool { return b.Link == "/category/mobile" }) != want ||
			!slices.ContainsFunc(banners, func(b backoffice.PublicHomeBanner) bool { return b.Link == "/category/earbuds" }) {
			t.Fatalf("unexpected promotional slides: %+v", banners)
		}
	}
	first, listingTag := readListing("", 1)
	if len(first.Products) != 1 || first.Products[0].Price == nil || *first.Products[0].Price != 1000 {
		t.Fatal(first)
	}
	checkHero(true)

	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Offers {
			if w.Offers[i].ID == "mobile" {
				w.Offers[i].Reserved = w.Offers[i].Stock
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, listingTag = readListing(listingTag, 0)
	unavailable := withReport(reportPath)
	if unavailable.Summary.Total != 1 || unavailable.Summary.Available != 0 || unavailable.MissingTotal != 1 || unavailable.Missing[0].Reason != "not-buyable" {
		t.Fatalf("unavailable report: %+v", unavailable)
	}
	checkHero(false)
	pdpRequest(t, h, "/storefront/products/mobile", http.StatusOK)
	selection := backoffice.ProductSelectionInput{VariantID: "mobile", OfferID: "mobile", Quantity: 1}
	productCall(t, h, http.MethodPost, selectionPath, "", selection, http.StatusConflict)

	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Offers = append(w.Offers,
			catalog.Offer{ID: "first-fast-mobile", ProductID: "mobile", VariantID: "mobile", StoreID: "fast", Stock: 2, Price: 1500, Version: 1},
			catalog.Offer{ID: "second-fast-mobile", ProductID: "mobile", VariantID: "mobile", StoreID: "fast", Stock: 1, Price: 1600, Version: 1},
			catalog.Offer{ID: "no-price-earbuds", ProductID: "earbuds", VariantID: "earbuds", StoreID: "fast", Stock: 1, Version: 1},
		)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	again, _ := readListing(listingTag, 1)
	if again.Products[0].Price == nil || *again.Products[0].Price != 1500 {
		t.Fatal(again.Products)
	}
	checkHero(true)
	recovery, _ := pdpRequest(t, h, "/storefront/products/mobile", http.StatusOK)
	selection.OfferID = "first-fast-mobile"
	if recovery.SelectedOfferID != backoffice.PublicReference("o", selection.OfferID) {
		t.Fatalf("wrong buybox: %+v", recovery)
	}
	productCall(t, h, http.MethodPost, selectionPath, "", selection, http.StatusOK)
	report := withReport("/backoffice/catalog/availability?store=fast")
	if report.Summary.Total != 2 || report.Summary.Available != 1 || report.MissingTotal != 1 || report.Missing[0].Reason != "no-price" {
		t.Fatalf("unexpected scoped coverage: %+v", report)
	}
	if report.Missing[0].ID != "earbuds" {
		t.Fatal(report.Missing)
	}
}

func TestCampaignProjectionPublishesScheduleAndRetainsStoppedLink(t *testing.T) {
	repo, _ := cachePostgres(t)
	ctx := context.Background()
	start, end := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	const slug = "available-campaign"
	set := func(published bool) {
		t.Helper()
		if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
			record := backoffice.HomeSectionRecord{ID: "campaign", CampaignSlug: slug}
			if published {
				record.Published = &backoffice.HomeSectionConfig{Title: "کمپین آزمایشی", Kind: backoffice.HomeProducts,
					Campaign: &backoffice.HomeCampaign{StartsAt: &start, EndsAt: &end},
					Products: &backoffice.HomeProductSource{Mode: "manual", ProductIDs: []string{"mobile"}, Limit: 5, MoreURL: "/search?section=" + slug}}
			}
			w.HomeSections = &backoffice.HomeSectionsState{LayoutVersion: 1, Items: []backoffice.HomeSectionRecord{record}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	set(true)
	stamp, err := repo.CatalogStamp(ctx, "")
	if err != nil || stamp.CampaignEpoch != 1 {
		t.Fatalf("campaign boundary not in stamp: %+v %v", stamp, err)
	}
	h := bootstrap.NewHTTPHandlerWithPublicCache(config.Config{Environment: "test"}, repo,
		backoffice.NewPublicCache(&publicMemoryCache{values: map[string][]byte{}}))
	path := "/storefront/catalog?section=" + slug + "&utm_source=social&utm_medium=organic"
	active := readJSON[backoffice.ListingResult](t, productCall(t, h, http.MethodGet, path, "", nil, http.StatusOK).Body.Bytes())
	if active.CampaignStatus != "active" || active.Total != 1 {
		t.Fatalf("wrong campaign availability: %+v", active)
	}
	set(false)
	stopped := readJSON[backoffice.ListingResult](t, productCall(t, h, http.MethodGet, path, "", nil, http.StatusOK).Body.Bytes())
	if stopped.CampaignStatus != "ended" || stopped.Total != 0 {
		t.Fatalf("wrong stopped state: %+v", stopped)
	}
}
