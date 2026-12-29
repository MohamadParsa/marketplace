package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSMSCampaignReportCountsConsentedLandingsAcrossServices(t *testing.T) {
	dsn := os.Getenv("MARKETPLACE_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set MARKETPLACE_TEST_POSTGRES_URL for the isolated PostgreSQL test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	options, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	control, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close(context.Background())
	schema := "sms_campaign_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	safe := pgx.Identifier{schema}.Sanitize()
	if _, err := control.Exec(ctx, "CREATE SCHEMA "+safe); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = control.Exec(context.Background(), "DROP SCHEMA "+safe+" CASCADE") }()
	options.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := reviewpostgres.Migrate(ctx, pool, os.DirFS(filepath.Join("..", "..", "..", "..", "db", "migrations"))); err != nil {
		t.Fatal(err)
	}
	storeRepo, err := reviewpostgres.New(ctx, pool, backofficememory.Fixture())
	if err != nil {
		t.Fatal(err)
	}
	adminRepo, err := reviewpostgres.New(ctx, pool, backofficememory.Fixture())
	if err != nil {
		t.Fatal(err)
	}
	store := bootstrap.NewHTTPHandlerWithRepository(config.Config{
		Environment: "test", WebSurface: "storefront",
		StorefrontVitrineMainHosts: "www.cherriva.ir,cherriva.ir",
	}, storeRepo)
	defer closeLogHandler(t, store)
	admin := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", WebSurface: "backoffice"}, adminRepo)
	defer closeLogHandler(t, admin)

	const reportPath = "/backoffice/observability/campaign/query"
	const validBody = `{"session_id":"301a0066-df8b-4b2c-b7e7-5f5c99ab4c88","campaign":"digital","content":"handsfree"}`
	post := func(body, origin, privacy string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "https://www.cherriva.ir/storefront/activity/sms-campaign-entry", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("Sec-GPC", privacy)
		rec := httptest.NewRecorder()
		store.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("entry returned %d, want %d: %s", rec.Code, status, rec.Body.String())
		}
	}
	const origin = "https://www.cherriva.ir"
	post(validBody, "https://other.example", "", http.StatusForbidden)
	post(strings.Replace(validBody, "digital", "user-09000000001", 1), origin, "", http.StatusBadRequest)
	post(strings.Replace(validBody, "handsfree", "unexpected", 1), origin, "", http.StatusBadRequest)
	post(strings.Replace(validBody, "301a0066", "115a0066", 1), origin, "1", http.StatusNoContent)
	post(validBody, origin, "", http.StatusNoContent)
	post(validBody, origin, "", http.StatusNoContent)
	post(strings.Replace(validBody, "handsfree", "powerbank", 1), origin, "", http.StatusNoContent)
	viewer := login(t, admin, "09000000005")
	owner := login(t, admin, "09000000001")
	payload := map[string]string{"model": "sms"}
	commerceHTTP(t, admin, "", "", http.MethodPost, reportPath, payload, "", http.StatusUnauthorized)
	commerceHTTP(t, admin, viewer, "", http.MethodPost, reportPath, payload, "", http.StatusForbidden)
	body := commerceHTTP(t, admin, owner, "", http.MethodPost, reportPath, payload, "", http.StatusOK)
	var report backoffice.CampaignReport
	if err := json.Unmarshal(body, &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Rows) != 2 || report.Rows[0].Content != "handsfree" || report.Rows[1].Content != "powerbank" {
		t.Fatalf("two separate links were not reported: %+v", report.Rows)
	}
	for _, row := range report.Rows {
		if row.Visits != 1 || row.Source != "cherriva" || row.Medium != "sms" || row.Campaign != "digital" {
			t.Fatalf("unexpected report or duplicate session: %+v", row)
		}
	}
	if strings.Contains(string(body), "301a0066") {
		t.Fatal("the aggregated report exposed a session ID")
	}
}
