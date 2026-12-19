package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestFinanceReportsSurfaceUsesReadOnlyScopedEndpoints(t *testing.T) {
	handler := bootstrap.NewHTTPHandler(config.Config{Environment: "test"})
	financeToken := loginAt(t, handler, "finance", "09000000004")["token"].(string)
	request := httptest.NewRequest(http.MethodGet, "/finance/reports?gateway_id=test-gateway&from=2026-12-01T00:00:00Z&to=2027-01-01T00:00:00Z", nil)
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance reports: %d (%s)", response.Code, response.Body.String())
	}
	sellerToken := loginAt(t, handler, "seller", "09120000002")["token"].(string)
	request = httptest.NewRequest(http.MethodGet, "/seller/finance/reports?store_id=s2", nil)
	request.Header.Set("Authorization", "Bearer "+sellerToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("seller cross-store report: %d", response.Code)
	}
}
