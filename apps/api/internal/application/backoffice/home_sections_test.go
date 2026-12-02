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
