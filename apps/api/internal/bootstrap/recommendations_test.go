package bootstrap_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestRecommendationsPostgresAvailabilityInvalidatesGlobalCache(t *testing.T) {
	repo, _ := cachePostgres(t)
	ctx := context.Background()
	seed := commerceSeed()
	seed.IconMedia[0].Data = iconPNG(t, 8)
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("gsp-product-%d", 88000+i)
		seed.Products = append(seed.Products, catalog.Product{ID: id, Name: id, Status: "published", CategoryID: "regular", Model: "shared", ImageID: "photo"})
		seed.Variants = append(seed.Variants, catalog.Variant{ID: "v-" + id, ProductID: id})
		seed.Offers = append(seed.Offers, catalog.Offer{ID: "o-" + id, ProductID: id, VariantID: "v-" + id, StoreID: "s1", Price: 1000000 + int64(i), Stock: 1})
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error { *w = seed; return nil }); err != nil {
		t.Fatal(err)
	}
	handler := bootstrap.NewHTTPHandlerWithPublicCache(config.Config{Environment: "test"}, repo, backoffice.NewPublicCache(&publicMemoryCache{values: map[string][]byte{}}))
	path := "/storefront/products/product/recommendations"
	before := cacheRequest(handler, path, "")
	if before.Code != http.StatusOK {
		t.Fatal(before.Code, before.Body.String())
	}
	etag := before.Header().Get("ETag")
	if cacheRequest(handler, path, etag).Code != http.StatusNotModified {
		t.Fatal("warm public recommendations cache missed")
	}
	first := backoffice.PublicReference("p", "gsp-product-88000")
	if !strings.Contains(before.Body.String(), first) {
		t.Fatal("recommendation does not use public references")
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error { w.Offers[1].Stock = 0; return nil }); err != nil {
		t.Fatal(err)
	}
	after := cacheRequest(handler, path, etag)
	if after.Code != 200 || strings.Contains(after.Body.String(), first) || after.Header().Get("ETag") == etag {
		t.Fatal("changing another product's stock did not invalidate recommendations", after.Code, after.Body.String())
	}
	cartPath := "/storefront/cart/recommendations"
	second := backoffice.PublicReference("p", "gsp-product-88001")
	req := commerceHTTP(t, handler, "", "", "POST", cartPath, map[string][]string{
		"product_ids": {"product"}, "exclude_ids": {second},
	}, "", 200)
	result := readJSON[struct {
		Products []backoffice.CompactRecommendation `json:"products"`
	}](t, req)
	if len(result.Products) != 5 ||
		slices.ContainsFunc(result.Products, func(card backoffice.CompactRecommendation) bool { return card.ID == first || card.ID == second }) {
		t.Fatalf("stale, excluded or publicly cached cart recommendation: %+v", result)
	}
	requestAs(t, handler, "", "POST", cartPath, `{"product_ids":["chr-v-dmFyaWFudA"]}`, 400)
}
