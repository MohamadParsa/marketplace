package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestLocalCampaignReportReadsStorefrontLogsWithoutWritingThem(t *testing.T) {
	temp := t.TempDir()
	storeDir := filepath.Join(temp, "storefront-events")
	repo := backofficememory.New(commerceSeed())
	storefront := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", WebSurface: "storefront", OperationLogDir: storeDir, CampaignPreview: true}, repo)
	defer closeLogHandler(t, storefront)
	adminSite := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test", WebSurface: "backoffice", OperationLogDir: filepath.Join(temp, "backoffice-events"),
		CampaignPreview: true, CampaignPreviewLogDir: storeDir}, repo)
	defer closeLogHandler(t, adminSite)

	request := httptest.NewRequest(http.MethodPost, "/storefront/activity/campaign-entry", nil)
	request.Header.Set("X-Cherriva-Campaign", "social|organic|audio-picks|hero|instagram;sms|sms|audio-picks|message|")
	response := httptest.NewRecorder()
	storefront.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatal(response.Code, response.Body.String())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := storefront.(interface{ FlushLogs(context.Context) error }).FlushLogs(ctx); err != nil {
		t.Fatal(err)
	}

	admin := login(t, adminSite, "09000000001")
	viewer := login(t, adminSite, "09000000005")
	const reportPath = "/backoffice/observability/campaign/query"
	commerceHTTP(t, adminSite, viewer, "", http.MethodPost, reportPath, map[string]string{"model": "last"}, "", http.StatusForbidden)
	for _, spec := range []struct{ model, channel string }{{"first", "social"}, {"last", "sms"}} {
		body := commerceHTTP(t, adminSite, admin, "", http.MethodPost, reportPath, map[string]string{"model": spec.model}, "", http.StatusOK)
		var report backoffice.CampaignReport
		if err := json.Unmarshal(body, &report); err != nil {
			t.Fatal(err)
		}
		if len(report.Rows) != 1 || report.Rows[0].Source != spec.channel || report.Rows[0].Visits != 1 {
			t.Fatalf("report must read events written by storefront: %+v", report.Rows)
		}
	}
}
