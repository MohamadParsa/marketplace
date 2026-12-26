package bootstrap_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestCategoryProductSEOUsesPreviewAndInvalidatesProductProjection(t *testing.T) {
	ctx := context.Background()
	repo, _ := cachePostgres(t)
	err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Categories[0].ProductSEOTemplate = &catalog.ProductSEOTemplate{
			Title: "خرید {product_name}", Description: "مشخصات {product_name} در {category_name}", IncludeSubcategories: true,
		}
		w.Categories[1].ParentID = w.Categories[0].ID
		w.Categories[1].ProductSEOTemplate = &catalog.ProductSEOTemplate{Description: "الگوی اختصاصی {category_name}"}
		w.Products[0].Content = &catalog.ProductContent{SEO: catalog.SEO{MetaTitle: "عنوان دستی", MetaKeywords: "کلیدواژه"}, NoIndex: true}
		w.Products = append(w.Products, catalog.Product{ID: "pending", CategoryID: w.Categories[0].ID, Status: "draft",
			ContentRevision: &catalog.ProductContentRevision{State: "pending"}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	h := bootstrap.NewHTTPHandlerWithPublicCache(config.Config{Environment: "test"}, repo,
		backoffice.NewPublicCache(&publicMemoryCache{values: map[string][]byte{}}))
	admin := login(t, h, "09000000001")
	viewer := login(t, h, "09000000005")
	const path = "/backoffice/catalog/product-seo/preview?category=mobile&version=1"
	requestAs(t, h, viewer, "GET", path+"&overwrite=false", "", 403)
	before, _ := pdpRequest(t, h, "/storefront/products/mobile", 200)
	preview := readJSON[backoffice.CategoryProductSEOPreview](t, requestAs(t, h, admin, "GET", path+"&overwrite=false", "", 200))
	if preview.Matched != 3 || preview.Changed != 2 || preview.Pending != 1 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	command := func(digest, key string, overwrite bool, status int) {
		t.Helper()
		body, err := json.Marshal(backoffice.Command{Action: "catalog.category.product-seo.apply", Target: "mobile", Version: 1, IdempotencyKey: key,
			ProductSEO: &backoffice.CategoryProductSEOApply{Digest: digest, Overwrite: overwrite}})
		if err != nil {
			t.Fatal(err)
		}
		requestAs(t, h, admin, "POST", "/backoffice/commands", string(body), status)
	}
	command(fmt.Sprintf("%064d", 0), "invalid-preview", false, 409)
	command(preview.Digest, "first-application", false, 204)
	command(preview.Digest, "first-application", false, 204)
	after, _ := pdpRequest(t, h, "/storefront/products/mobile", 200)
	if after.URL != before.URL || after.Content.SEO.MetaTitle != "عنوان دستی" || after.Content.SEO.MetaDescription != "مشخصات کالای mobile در mobile" ||
		after.Content.SEO.MetaKeywords != "کلیدواژه" || !after.Content.NoIndex {
		t.Fatalf("wrong public product: %+v", after.Content)
	}
	child, _ := pdpRequest(t, h, "/storefront/products/earbuds", 200)
	if child.Content.SEO.MetaDescription != "الگوی اختصاصی earbuds" {
		t.Fatalf("child did not use own template: %+v", child.Content.SEO)
	}
	command(preview.Digest, "stale-preview", false, 409)
	preview = readJSON[backoffice.CategoryProductSEOPreview](t, requestAs(t, h, admin, "GET", path+"&overwrite=true", "", 200))
	if preview.Changed != 1 {
		t.Fatalf("overwrite preview: %+v", preview)
	}
	command(preview.Digest, "overwrite-application", true, 204)
	rewritten, _ := pdpRequest(t, h, "/storefront/products/mobile", 200)
	if rewritten.Content.SEO.MetaTitle != "خرید کالای mobile" {
		t.Fatalf("explicit overwrite not applied: %+v", rewritten.Content.SEO)
	}
}
