package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestHomeCacheManualRefreshAcrossProcesses(t *testing.T) {
	repo, db := cachePostgres(t)
	ctx := context.Background()
	store := &publicMemoryCache{values: map[string][]byte{}}
	cache := backoffice.NewPublicCache(store)
	site := httptest.NewServer(bootstrap.NewHTTPHandlerWithPublicCache(config.Config{Environment: "test"}, repo, cache))
	defer site.Close()
	siteHandler := site.Config.Handler

	other, err := reviewpostgres.New(ctx, db, backoffice.Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	admin := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", StorefrontPublicBaseURL: site.URL}, other)
	adminToken := login(t, admin, "09000000001")
	viewerToken := login(t, admin, "09000000005")
	refresh := func(token, key string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("POST", "/backoffice/home-cache/refresh", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Idempotency-Key", key)
		recorder := httptest.NewRecorder()
		admin.ServeHTTP(recorder, request)
		return recorder
	}

	for _, path := range []string{"/storefront/home", "/storefront/catalog?category=mobile", "/storefront/products/mobile"} {
		if r := cacheRequest(siteHandler, path, ""); r.Code != 200 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	reads := repo.publicReads.Load()
	if r := refresh(viewerToken, "viewer"); r.Code != http.StatusForbidden {
		t.Fatal("viewer could refresh", r.Code)
	}
	if r := refresh(adminToken, ""); r.Code != http.StatusBadRequest {
		t.Fatal("missing idempotency key was accepted", r.Code)
	}
	for range 2 {
		r := refresh(adminToken, "refresh-home")
		var data struct {
			Revision int64  `json:"revision"`
			Warm     string `json:"warm"`
		}
		if e := json.Unmarshal(r.Body.Bytes(), &data); r.Code != 200 || e != nil || data.Revision != 1 || data.Warm != "rebuilt" {
			t.Fatal(r.Code, r.Body.String(), e)
		}
	}
	for _, path := range []string{"/storefront/home", "/storefront/catalog?category=mobile", "/storefront/products/mobile"} {
		if r := cacheRequest(siteHandler, path, ""); r.Code != 200 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	if repo.publicReads.Load() != reads+1 {
		t.Fatalf("the storefront must rebuild home once, preserve PDP/PLP, and reuse the refreshed entry: %d → %d", reads, repo.publicReads.Load())
	}
	var auditCount int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM catalog_public_home_cache_events").Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatal("manual refresh audit missing or duplicated", auditCount, err)
	}
}
