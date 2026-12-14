package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func staffPerformanceFixture(t testing.TB) (*postgresrepo.Repository, *pgxpool.Pool, http.Handler, catalog.Category) {
	t.Helper()
	dsn := os.Getenv("MARKETPLACE_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("PostgreSQL integration requires a test DSN")
	}
	ctx := context.Background()
	control, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := fmt.Sprintf("staff_perf_%d", time.Now().UnixNano())
	schema := pgx.Identifier{schemaName}.Sanitize()
	t.Cleanup(func() { control.Close(ctx) })
	if _, err := control.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := control.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schemaName
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgresrepo.Migrate(ctx, pool, os.DirFS(filepath.Join("..", "..", "..", "..", "db", "migrations"))); err != nil {
		t.Fatal(err)
	}

	seed := commerceSeed()
	for i := range seed.Categories {
		seed.Categories[i].EnglishName = "Fixture Category " + fmt.Sprint(i)
	}
	for i := range 96 {
		seed.Products = append(seed.Products, catalog.Product{
			ID: "staff-fixture-" + fmt.Sprint(i), Name: "کالای آزمایشی", CategoryID: seed.Categories[0].ID,
			Description: strings.Repeat("محتوای آزمایشی کالا ", 250), Status: "draft", Version: 1,
		})
	}
	for i := range 25 {
		id := "staff-deposit-" + fmt.Sprint(i)
		seed.Commerce.Deposits = append(seed.Commerce.Deposits, commerce.Deposit{
			ID: id, UserID: seed.Users[0].ID, Amount: 10000, ReferenceKey: id, Status: "pending", Version: 1,
		})
	}
	pixels := image.NewRGBA(image.Rect(0, 0, 640, 320))
	rng := rand.New(rand.NewSource(11))
	_, _ = rng.Read(pixels.Pix)
	var raster bytes.Buffer
	if err := png.Encode(&raster, pixels); err != nil {
		t.Fatal(err)
	}
	seed.BannerAssets = append(seed.BannerAssets, content.BannerAsset{ID: "staff-banner-image", Data: raster.Bytes(), Width: 640, Height: 320})
	banner := backoffice.HomeSectionConfig{Kind: backoffice.HomeBannerSingle, Title: "بنر آزمایشی",
		Banners: []backoffice.HomeBannerItem{{DesktopID: "staff-banner-image", MobileID: "staff-banner-image", Link: "/search"}}}
	seed.HomeSections = &backoffice.HomeSectionsState{
		Items: []backoffice.HomeSectionRecord{{ID: "staff-banner", Version: 1, Draft: banner, Published: &banner}},
		Order: []string{"staff-banner"}, LayoutVersion: 1,
	}
	repo, err := postgresrepo.NewReview(ctx, pool, seed)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return repo, pool, bootstrap.NewHTTPHandlerWithRepository(gatewaySettingsConfig(), repo), snapshot.Categories[0]
}

func staffCategoryCommand(category catalog.Category, n int) backoffice.Command {
	return backoffice.Command{
		Action: "catalog.category.update", Target: category.ID, Version: category.Version + n,
		IdempotencyKey: fmt.Sprintf("staff-catalog-%d", n),
		Catalog: &backoffice.CatalogInput{
			Name: fmt.Sprintf("دسته آزمایشی %d", n), EnglishName: category.EnglishName,
			ParentID: category.ParentID, Published: category.Published,
		},
	}
}

func TestPostgresStaffDirectoryAndCatalogSavePreserveProjections(t *testing.T) {
	repo, pool, handler, category := staffPerformanceFixture(t)
	ctx := context.Background()
	readVersions := func() (workspace, banner, deposit, offer string) {
		t.Helper()
		err := pool.QueryRow(ctx, `
			SELECT s.xmin::text, md5(v.payload->>'banner_assets'),
				(SELECT xmin::text FROM commerce_deposits ORDER BY id LIMIT 1),
				(SELECT revision::text FROM catalog_public_products WHERE id='product')
			FROM review_workspace_storage s JOIN review_workspace v USING(singleton) WHERE s.singleton`).Scan(&workspace, &banner, &deposit, &offer)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	original, bannerVersion, depositVersion, productRevision := readVersions()
	if err := repo.Update(ctx, func(*backoffice.Workspace) error { return nil }); err != nil {
		t.Fatal(err)
	}
	afterNoop, _, _, _ := readVersions()
	if afterNoop != original {
		t.Fatal("no-op rewrote authoritative workspace")
	}

	admin := login(t, handler, "09000000001")
	seller := sellerLogin(t, handler, "09120000002")
	const directoryPath = "/backoffice/workspace?view=catalog-directory"
	directory := readJSON[backoffice.Workspace](t, commerceHTTP(t, handler, admin, "", "GET", directoryPath, nil, "", 200))
	if len(directory.Categories) == 0 || len(directory.Products) < 96 || len(directory.BannerAssets) != 0 || len(directory.Offers) != 0 {
		t.Fatal("unexpected catalog directory data")
	}
	for _, p := range directory.Products {
		if p.Description != "" || p.Content != nil {
			t.Fatal("directory included product content")
		}
	}
	commerceHTTP(t, handler, seller, "", "GET", "/seller/workspace?view=catalog-directory", nil, "", 403)

	command := staffCategoryCommand(category, 0)
	newSlug := "staff-fixture-renamed"
	command.Catalog.Slug, command.Catalog.ConfirmSlugChange = &newSlug, true
	commerceHTTP(t, handler, admin, "", "POST", "/backoffice/commands", command, "", 204)
	commerceHTTP(t, handler, admin, "", "POST", "/backoffice/commands", command, "", 204)
	conflict := command
	conflict.IdempotencyKey = "staff-conflict"
	commerceHTTP(t, handler, admin, "", "POST", "/backoffice/commands", conflict, "", 409)
	_, bannerAfter, depositAfter, productAfter := readVersions()
	if bannerAfter != bannerVersion || depositAfter != depositVersion || productAfter != productRevision {
		t.Fatal("category edit changed unrelated media, finance or product projections")
	}
	for _, alias := range []string{category.Slug, newSlug} {
		var ownerID string
		if err := pool.QueryRow(ctx, "SELECT category_id FROM catalog_category_urls WHERE token=$1", alias).Scan(&ownerID); err != nil || ownerID != category.ID {
			t.Fatalf("category alias %q ownership: %q, %v", alias, ownerID, err)
		}
	}
	public, err := repo.PublicCatalog(ctx, "")
	if err != nil || len(public.Products) < 96 || public.Categories[0].Slug != newSlug {
		t.Fatalf("public catalog did not retain the products and publish the new slug: %v", err)
	}
	asset, err := repo.ReadPublicBannerMedia(ctx, "staff-banner-image")
	if err != nil || len(asset.Data) == 0 {
		t.Fatalf("published banner disappeared: %v", err)
	}
}

func BenchmarkStaffWorkspaceHTTP(b *testing.B) {
	for _, path := range []string{"catalog-directory", "full-workspace", "category-save"} {
		b.Run(path, func(b *testing.B) {
			_, _, handler, category := staffPerformanceFixture(b)
			admin := staffBenchmarkLogin(b, handler)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				switch path {
				case "catalog-directory":
					staffBenchmarkRequest(b, handler, admin, "GET", "/backoffice/workspace?view=catalog-directory", nil, 200)
				case "full-workspace":
					staffBenchmarkRequest(b, handler, admin, "GET", "/backoffice/workspace", nil, 200)
				case "category-save":
					staffBenchmarkRequest(b, handler, admin, "POST", "/backoffice/commands", staffCategoryCommand(category, i), 204)
				}
			}
		})
	}
}

func staffBenchmarkLogin(b *testing.B, handler http.Handler) string {
	b.Helper()
	rec := staffBenchmarkRequest(b, handler, "", "POST", "/backoffice/auth/request-otp", map[string]string{"phone": "09000000001"}, 202)
	var request struct {
		RequestID string `json:"request_id"`
		TestCode  string `json:"test_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &request); err != nil {
		b.Fatal(err)
	}
	reply := staffBenchmarkRequest(b, handler, "", "POST", "/backoffice/auth/verify-otp", map[string]string{"request_id": request.RequestID, "code": request.TestCode}, 200)
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(reply.Body.Bytes(), &session); err != nil || session.Token == "" {
		b.Fatalf("benchmark login failed: %v", err)
	}
	return session.Token
}

func staffBenchmarkRequest(b *testing.B, handler http.Handler, token, method, path string, body any, status int) *httptest.ResponseRecorder {
	b.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			b.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != status {
		b.Fatalf("%s %s: got %d, want %d", method, path, rec.Code, status)
	}
	return rec
}
