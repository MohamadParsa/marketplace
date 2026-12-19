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
	adminToken := loginAt(t, handler, "backoffice", "09000000001")["token"].(string)
	adminReport := "/backoffice/finance/reports"
	for _, tc := range []struct {
		name, path, token string
		want              int
	}{
		{"backoffice admin", adminReport, adminToken, http.StatusOK},
		{"backoffice viewer", adminReport, loginAt(t, handler, "backoffice", "09000000005")["token"].(string), http.StatusForbidden},
		{"financial surface session", adminReport, financeToken, http.StatusUnauthorized},
		{"guest", adminReport, "", http.StatusUnauthorized},
		{"admin on dedicated surface endpoint", "/finance/reports", adminToken, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.token != "" {
				request.Header.Set("Authorization", "Bearer "+tc.token)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.want || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("report: got %d and cache %q (%s), want %d and no-store", response.Code, response.Header().Get("Cache-Control"), response.Body.String(), tc.want)
			}
		})
	}
	sellerToken := loginAt(t, handler, "seller", "09120000002")["token"].(string)
	request = httptest.NewRequest(http.MethodGet, adminReport, nil)
	request.Header.Set("Authorization", "Bearer "+sellerToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("seller on backoffice report: %d", response.Code)
	}
	request = httptest.NewRequest(http.MethodGet, "/seller/finance/reports?store_id=s2", nil)
	request.Header.Set("Authorization", "Bearer "+sellerToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("seller cross-store report: %d", response.Code)
	}
}
