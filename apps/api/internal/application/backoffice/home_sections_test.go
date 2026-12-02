package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestHomeSectionDraftAndAccess(t *testing.T) {
	service, _ := testService()
	ctx := context.Background()
	editor := actor(identity.RoleOperations)
	viewer := actor(identity.RoleViewer)
	config := backoffice.HomeSectionConfig{Kind: backoffice.HomeCircles, Title: "  دسته‌ها  "}
	create := backoffice.Command{Action: "home-section.save", HomeSection: &config, IdempotencyKey: "create-section"}
	if err := service.Execute(ctx, editor, create); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("description required: %v", err)
	}
	config.Description = "دسته‌های منتخب"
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
	if row.Draft.Title != "دسته‌ها" || row.Published != nil {
		t.Fatalf("unexpected initial draft: %+v", row)
	}
	publish := backoffice.Command{Action: "home-section.publish", Target: row.ID, Version: row.Version, Value: "publish", IdempotencyKey: "publish-section"}
	if err = service.Execute(ctx, editor, publish); !errors.Is(err, backoffice.ErrInvalid) {
		t.Fatalf("incomplete section was publishable: %v", err)
	}
	update := backoffice.Command{Action: "home-section.save", Target: row.ID, Version: row.Version, HomeSection: &config, IdempotencyKey: "edit-section"}
	if err = service.Execute(ctx, editor, update); err != nil {
		t.Fatal(err)
	}
	if err = service.Execute(ctx, editor, publish); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("stale publication did not conflict: %v", err)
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
