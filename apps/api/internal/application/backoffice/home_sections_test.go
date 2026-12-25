package backoffice_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestHomeSectionDraftAndAccess(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	editor := actor(identity.RoleOperations)
	viewer := actor(identity.RoleViewer)
	config := backoffice.HomeSectionConfig{Kind: backoffice.HomeCircles, Title: "  دسته‌ها  "}
	create := backoffice.Command{Action: "home-section.save", HomeSection: &config, IdempotencyKey: "create-section"}
	if err := service.Execute(ctx, viewer, create); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("viewer was allowed to write: %v", err)
	}
	if err := service.Execute(ctx, editor, create); err != nil {
		t.Fatal(err)
	}
	if err := service.Execute(ctx, editor, create); err != nil {
		t.Fatal(err)
	}
	list, err := service.ReadHomeSections(ctx, viewer)
	if err != nil || len(list.Items) != 1 || list.CanEdit || list.CanPublish {
		t.Fatalf("unexpected viewer response: %+v, %v", list, err)
	}
	row := list.Items[0]
	if row.Draft.Title != "دسته‌ها" || row.Draft.Description != "" || row.Published != nil {
		t.Fatalf("unexpected initial draft: %+v", row)
	}
	publish := backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: row.Version, Value: "publish", IdempotencyKey: "publish-section"}
	if err = service.Execute(ctx, editor, publish); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("incomplete section was publishable: %v", err)
	}
	config.Title = "   "
	update := backoffice.Command{Action: "home-section.save", Target: row.ID, Version: row.Version, HomeSection: &config, IdempotencyKey: "edit-section"}
	if err = service.Execute(ctx, editor, update); err != nil {
		t.Fatal(err)
	}
	if err = service.Execute(ctx, editor, publish); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("stale publication did not conflict: %v", err)
	}
	list, err = service.ReadHomeSections(ctx, viewer)
	if err != nil || list.Items[0].Draft.Title != "" || list.Items[0].Draft.Description != "" {
		t.Fatalf("empty section copy was not saved: %+v, %v", list, err)
	}
}

func TestHomeSectionBannerSlotsAndPrivateDraftMedia(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	editor := actor(identity.RoleOperations)
	img := bannerPNG(t, 32, 16)
	for _, row := range []struct {
		kind  backoffice.HomeSectionKind
		count int
	}{{backoffice.HomeBannerSingle, 1}, {backoffice.HomeBannerPair, 2}, {backoffice.HomeBannerRow, 4}, {backoffice.HomeBannerGrid, 4}} {
		config := backoffice.HomeSectionConfig{Kind: row.kind, Title: string(row.kind), Description: "شرح"}
		create := backoffice.Command{Action: "home-section.save", HomeSection: &config, IdempotencyKey: "create-" + string(row.kind)}
		if err := service.Execute(ctx, editor, create); !errors.Is(err, backoffice.ErrInvalid) {
			t.Fatalf("%s accepted incorrect slots: %v", row.kind, err)
		}
		for i := 0; i < row.count; i++ {
			config.Banners = append(config.Banners, backoffice.HomeBannerItem{Link: "/search"})
		}
		if err := service.Execute(ctx, editor, create); err != nil {
			t.Fatal(err)
		}
	}
	list, err := service.ReadHomeSections(ctx, editor)
	if err != nil || len(list.Items) != 4 {
		t.Fatal(err)
	}
	row := list.Items[0]
	desktop, err := service.SetHomeSectionMedia(ctx, editor, row.ID, "desktop-0", row.Version, "desktop", img)
	if err != nil {
		t.Fatal(err)
	}
	mobile, err := service.SetHomeSectionMedia(ctx, editor, row.ID, "mobile-0", desktop.Version, "mobile", img)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadBannerMedia(ctx, nil, mobile.AssetID); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("private image leaked: %v", err)
	}
	if _, err := service.ReadBannerMedia(ctx, &editor, mobile.AssetID); err != nil {
		t.Fatal(err)
	}
	publish := backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: mobile.Version, Value: "publish", IdempotencyKey: "publish-banner-section"}
	if err := service.Execute(ctx, editor, publish); err != nil {
		t.Fatal(err)
	}
	fresh, err := service.SetHomeSectionMedia(ctx, editor, row.ID, "desktop-0", mobile.Version+1, "new-desktop", img)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadBannerMedia(ctx, nil, fresh.AssetID); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("replacement was served before publication: %v", err)
	}
	if _, err := service.ReadBannerMedia(ctx, nil, desktop.AssetID); err != nil {
		t.Fatalf("published image was revoked by draft change: %v", err)
	}
	publish.Version, publish.IdempotencyKey = fresh.Version, "republish-banner-section"
	if err := service.Execute(ctx, editor, publish); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadBannerMedia(ctx, nil, desktop.AssetID); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("removed image remained public after replacement: %v", err)
	}
}

func TestHomeSlideshowPublication(t *testing.T) {
	service, repo := testService()
	ctx := context.Background()
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Categories {
			if w.Categories[i].ID == "mobile" || w.Categories[i].ID == "c3" {
				w.Categories[i].Published = true
			}
		}
		w.Products = append(w.Products, catalog.Product{ID: "hero-test-product", CategoryID: "mobile", Name: "آزمایش", Status: "published"})
		w.Variants = append(w.Variants, catalog.Variant{ID: "hero-test-variant", ProductID: "hero-test-product"})
		w.Offers = append(w.Offers, catalog.Offer{ID: "hero-test-offer", ProductID: "hero-test-product", VariantID: "hero-test-variant", StoreID: "s1", Price: 1000, Stock: 1})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	editor := actor(identity.RoleOperations)
	config := backoffice.HomeSectionConfig{Kind: backoffice.HomeSlideshow, Title: "دسته‌ها", Description: "اسلایدهای دسته‌بندی", IntervalSeconds: 2}
	save := backoffice.Command{Action: "home-section.save", HomeSection: &config, IdempotencyKey: "create-show"}
	if err := service.Execute(ctx, editor, save); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("invalid interval: %v", err)
	}
	config.IntervalSeconds = 6
	config.Banners = []backoffice.HomeBannerItem{{Link: "//other.example"}}
	if err := service.Execute(ctx, editor, save); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("invalid destination: %v", err)
	}
	config.Banners = nil
	if err := service.Execute(ctx, editor, save); err != nil {
		t.Fatal(err)
	}
	list, _ := service.ReadHomeSections(ctx, editor)
	row := list.Items[0]
	publish := backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: row.Version, Value: "publish", IdempotencyKey: "publish-show"}
	if err := service.Execute(ctx, editor, publish); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("published an empty slideshow: %v", err)
	}
	for range 5 {
		config.Banners = append(config.Banners, backoffice.HomeBannerItem{Link: " /category/mobile ", Alt: " گوشی موبایل "})
	}
	save.Target, save.Version, save.IdempotencyKey = row.ID, row.Version, "edit-show"
	if err := service.Execute(ctx, editor, save); err != nil {
		t.Fatal(err)
	}
	row.Version++
	img := bannerPNG(t, 24, 16)
	for i := range config.Banners {
		for _, device := range []string{"desktop", "mobile"} {
			slot := fmt.Sprintf("%s-%d", device, i)
			result, err := service.SetHomeSectionMedia(ctx, editor, row.ID, slot, row.Version, "show-"+slot, img)
			if err != nil {
				t.Fatal(err)
			}
			row.Version = result.Version
		}
	}
	publish.Version = row.Version
	if err := service.Execute(ctx, editor, publish); err != nil {
		t.Fatal(err)
	}
	order := []string{row.ID}
	if err := service.Execute(ctx, editor, backoffice.Command{Action: "home-section.layout", HomeOrder: &order, IdempotencyKey: "layout-show"}); err != nil {
		t.Fatal(err)
	}
	home, err := service.PublicHome(ctx)
	if err != nil || home.Managed == nil || len(*home.Managed) != 1 {
		t.Fatalf("missing public slideshow: %+v, %v", home.Managed, err)
	}
	slideshow := (*home.Managed)[0]
	if slideshow.Kind != backoffice.HomeSlideshow || slideshow.IntervalSeconds != 6 || len(slideshow.Banners) != 5 {
		t.Fatalf("incorrect slideshow payload: %+v", slideshow)
	}
	last := slideshow.Banners[4]
	if last.Link != "/category/mobile" || last.Alt != "گوشی موبایل" || last.DesktopURL == "" || last.MobileURL == "" {
		t.Fatalf("incorrect last slide: %+v", last)
	}
}

func TestHomeCategoryTilesUseSafeAppearanceAndPublishBuiltInIcon(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	editor := actor(identity.RoleOperations)
	config := backoffice.HomeSectionConfig{Kind: backoffice.HomeCategoryTiles, Title: "دسته‌ها", Description: "شرح",
		Appearance: &backoffice.HomePalette{Background: "url(/not-a-color)"},
		Circles:    []backoffice.HomeCircleItem{{Title: "گوشی", Icon: "mobile", Link: "/category/mobile"}}}
	save := backoffice.Command{Action: "home-section.save", HomeSection: &config, IdempotencyKey: "create-rectangular"}
	if err := service.Execute(ctx, editor, save); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("non-color CSS was accepted: %v", err)
	}
	config.Appearance.Background = "#F5E1EB"
	if err := service.Execute(ctx, editor, save); err != nil {
		t.Fatal(err)
	}
	list, _ := service.ReadHomeSections(ctx, editor)
	row := list.Items[0]
	if err := service.Execute(ctx, editor, backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: row.Version,
		Value: "publish", IdempotencyKey: "publish-rectangular"}); err != nil {
		t.Fatalf("built-in icon should not require uploaded media: %v", err)
	}
}

func TestPublicHomeOmitsEmptyManagedSections(t *testing.T) {
	section := func(id string, config backoffice.HomeSectionConfig) backoffice.HomeSectionRecord {
		return backoffice.HomeSectionRecord{ID: id, Draft: config, Published: &config}
	}
	w := backoffice.Workspace{HomeSections: &backoffice.HomeSectionsState{
		LayoutVersion: 1,
		Order:         []string{"stock", "special", "show", "categories"},
		Items: []backoffice.HomeSectionRecord{
			section("stock", backoffice.HomeSectionConfig{Kind: backoffice.HomeProducts, Products: &backoffice.HomeProductSource{
				Mode: "manual", Limit: 5, ProductIDs: []string{"unavailable"},
			}}),
			section("special", backoffice.HomeSectionConfig{Kind: backoffice.HomeSpecialOffers, Products: &backoffice.HomeProductSource{Limit: 5}}),
			section("show", backoffice.HomeSectionConfig{Kind: backoffice.HomeSlideshow, Banners: []backoffice.HomeBannerItem{
				{DesktopID: "desktop-only", Link: "/category/mobile"},
			}}),
			section("categories", backoffice.HomeSectionConfig{Kind: backoffice.HomeCategoryTiles, Circles: []backoffice.HomeCircleItem{
				{Title: "گوشی", Link: "/category/mobile"},
			}}),
		},
	}}
	home := backoffice.BuildHome(w)
	if home.Managed == nil || len(*home.Managed) != 1 || (*home.Managed)[0].ID != "categories" {
		t.Fatalf("expected only the available category tiles, got %+v", home.Managed)
	}
	if len(w.HomeSections.Order) != 4 {
		t.Fatal("filtering the public response changed the stored layout")
	}
}

func TestSellerHomeSectionUsesOnlyTheLinkedSellersOffers(t *testing.T) {
	ctx := context.Background()
	service, repo := toleranceService(t, 0, 0)
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Products {
			if w.Products[i].ID == "mobile-sample" {
				w.Products[i].ImageID = "rail-image"
			}
		}
		w.IconMedia = append(w.IconMedia, catalog.IconMedia{ID: "rail-image", Data: []byte{1}})
		for i := range w.Stores {
			if w.Stores[i].ID == "s1" {
				w.Stores[i].Slug = "test-seller"
			}
		}
		for i := range w.Offers {
			if w.Offers[i].ID == "mob-a-black" {
				w.Offers[i].Price = 12000
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	editor := actor(identity.RoleOperations)
	cfg := backoffice.HomeSectionConfig{Kind: backoffice.HomeProducts, Title: "فروشندهٔ نمونه", Description: "کالاهای موجود",
		Products: &backoffice.HomeProductSource{Mode: "seller", Limit: 5, MoreURL: "https://www.cherriva.ir/seller/test-seller"}}
	save := backoffice.Command{Action: "home-section.save", HomeSection: &cfg, IdempotencyKey: "create-seller-rail"}
	if err := service.Execute(ctx, editor, save); err != nil {
		t.Fatal(err)
	}
	state, err := service.ReadHomeSections(ctx, editor)
	if err != nil {
		t.Fatal(err)
	}
	row := state.Items[0]
	publish := backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: row.Version, Value: "publish", IdempotencyKey: "publish-seller-rail"}
	if err := service.Execute(ctx, editor, publish); err != nil {
		t.Fatal(err)
	}
	order := []string{row.ID}
	if err := service.Execute(ctx, editor, backoffice.Command{Action: "home-section.layout", Version: state.LayoutVersion, HomeOrder: &order, IdempotencyKey: "place-seller-rail"}); err != nil {
		t.Fatal(err)
	}
	workspace, _ := repo.Snapshot(ctx)
	home := backoffice.BuildHome(workspace)
	if home.Managed == nil || len(*home.Managed) != 1 {
		t.Fatalf("seller rail missing: %+v", home.Managed)
	}
	rail := (*home.Managed)[0].Rail
	if rail.URL != "/seller/test-seller" || len(rail.Products) != 1 || rail.Products[0].OfferID != "mob-a-black" || rail.Products[0].Price != 12000 {
		t.Fatalf("rail used another seller or a wrong link: %+v", rail)
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Offers {
			if w.Offers[i].StoreID == "s1" {
				w.Offers[i].Stock = w.Offers[i].Reserved
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	workspace, _ = repo.Snapshot(ctx)
	home = backoffice.BuildHome(workspace)
	if home.Managed == nil || len(*home.Managed) != 0 {
		t.Fatal("out-of-stock seller rail must be hidden")
	}
	cfg.Products.MoreURL = "https://example.test/seller/test-seller"
	save.IdempotencyKey = "external-seller-rail"
	if err := service.Execute(ctx, editor, save); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("external seller URL accepted: %v", err)
	}
}

func TestHomeCircleMediaAndOrder(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	editor := actor(identity.RoleOperations)
	config := backoffice.HomeSectionConfig{Kind: backoffice.HomeCircles, Title: "برندها", Description: "شرح",
		Circles: []backoffice.HomeCircleItem{{Title: "یک", Link: "/search?q=one"}, {Title: "دو", Link: "/search?q=two"}}}
	create := backoffice.Command{Action: "home-section.save", HomeSection: &config, IdempotencyKey: "create-circles"}
	if err := service.Execute(ctx, editor, create); err != nil {
		t.Fatal(err)
	}
	list, _ := service.ReadHomeSections(ctx, editor)
	row := list.Items[0]
	publish := backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: row.Version, Value: "publish", IdempotencyKey: "publish-circles"}
	if err := service.Execute(ctx, editor, publish); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("published circles without media: %v", err)
	}
	img := bannerPNG(t, 12, 12)
	for _, slot := range []string{"circle-0", "circle-1"} {
		result, err := service.SetHomeSectionMedia(ctx, editor, row.ID, slot, row.Version, "upload-"+slot, img)
		if err != nil {
			t.Fatal(err)
		}
		row.Version = result.Version
	}
	list, _ = service.ReadHomeSections(ctx, editor)
	row = list.Items[0]
	config = row.Draft
	config.Circles[0], config.Circles[1] = config.Circles[1], config.Circles[0]
	if err := service.Execute(ctx, editor, backoffice.Command{Action: "home-section.save", HomeSection: &config, Target: row.ID, Version: row.Version, IdempotencyKey: "reorder-circles"}); err != nil {
		t.Fatal(err)
	}
	publish.Version = row.Version + 1
	if err := service.Execute(ctx, editor, publish); err != nil {
		t.Fatal(err)
	}
	list, _ = service.ReadHomeSections(ctx, editor)
	items := list.Items[0].Published.Circles
	if items[0].Title != "دو" || items[0].Link != "/search?q=two" || items[0].AssetID == "" || items[0].AssetID == items[1].AssetID {
		t.Fatalf("item did not retain its media and link after reorder: %+v", items)
	}
}

func TestHomeLayoutVersionAndPublishedOrder(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	editor := actor(identity.RoleOperations)
	viewer := actor(identity.RoleViewer)
	home, err := service.PublicHome(ctx)
	if err != nil || home.Managed != nil {
		t.Fatalf("unconfigured home should use the existing template: %v", err)
	}
	config := backoffice.HomeSectionConfig{Kind: backoffice.HomeCircles, Description: "شرح",
		Circles: []backoffice.HomeCircleItem{{Title: "آیتم", Link: "/search"}}}
	for _, title := range []string{"نخست", "دوم", "پیش‌نویس", "منتخب‌نشده"} {
		config.Title = title
		if err := service.Execute(ctx, editor, backoffice.Command{Action: "home-section.save", HomeSection: &config, IdempotencyKey: "create-" + title}); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := service.ReadHomeSections(ctx, editor)
	for _, i := range []int{0, 1, 3} {
		row := list.Items[i]
		media, err := service.SetHomeSectionMedia(ctx, editor, row.ID, "circle-0", row.Version, "media-"+row.ID, bannerPNG(t, 12, 12))
		if err != nil {
			t.Fatal(err)
		}
		if err := service.Execute(ctx, editor, backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: media.Version, Value: "publish", IdempotencyKey: "publish-" + row.ID}); err != nil {
			t.Fatal(err)
		}
	}
	order := []string{list.Items[1].ID, list.Items[2].ID, list.Items[0].ID}
	layout := backoffice.Command{Action: "home-section.layout", HomeOrder: &order, IdempotencyKey: "save-layout"}
	if err := service.Execute(ctx, viewer, layout); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("viewer could save layout: %v", err)
	}
	duplicate := []string{order[0], order[0]}
	layout.HomeOrder = &duplicate
	if err := service.Execute(ctx, editor, layout); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("duplicate layout was accepted: %v", err)
	}
	layout.HomeOrder = &order
	if err := service.Execute(ctx, editor, layout); err != nil {
		t.Fatal(err)
	}
	home, err = service.PublicHome(ctx)
	if err != nil || home.Managed == nil || len(*home.Managed) != 2 || (*home.Managed)[0].ID != order[0] || (*home.Managed)[1].ID != order[2] {
		t.Fatalf("public order should only include selected published sections: %+v, %v", home.Managed, err)
	}
	empty := []string{}
	layout.HomeOrder, layout.IdempotencyKey = &empty, "clear-layout"
	if err := service.Execute(ctx, editor, layout); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("stale layout was accepted: %v", err)
	}
	layout.Version = 1
	if err := service.Execute(ctx, editor, layout); err != nil {
		t.Fatal(err)
	}
	home, err = service.PublicHome(ctx)
	if err != nil || home.Managed == nil || len(*home.Managed) != 0 {
		t.Fatalf("explicitly empty layout should be distinct from the existing template: %+v, %v", home.Managed, err)
	}
}
