package httptransport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublicPLPCORSUsesAllowlistAndGETOnly(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router := publicCORS(next, "https://catalog.example.test")

	allowed := httptest.NewRequest(http.MethodGet, "/storefront/catalog", nil)
	allowed.Header.Set("Origin", "https://catalog.example.test")
	allowedOut := httptest.NewRecorder()
	router.ServeHTTP(allowedOut, allowed)
	if allowedOut.Code != http.StatusOK || allowedOut.Header().Get("Access-Control-Allow-Origin") != "https://catalog.example.test" {
		t.Fatalf("allowed PLP request returned %d %#v", allowedOut.Code, allowedOut.Header())
	}

	preflight := httptest.NewRequest(http.MethodOptions, "/storefront/catalog", nil)
	preflight.Header.Set("Origin", "https://catalog.example.test")
	preflightOut := httptest.NewRecorder()
	router.ServeHTTP(preflightOut, preflight)
	if preflightOut.Code != http.StatusNoContent || preflightOut.Header().Get("Access-Control-Allow-Methods") != "GET, OPTIONS" {
		t.Fatalf("PLP preflight returned %d %#v", preflightOut.Code, preflightOut.Header())
	}

	for _, path := range []string{"/storefront/catalog", "/storefront/account/me"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Origin", "https://attacker.example.test")
		out := httptest.NewRecorder()
		router.ServeHTTP(out, request)
		if out.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("unapproved origin received CORS on %s", path)
		}
	}
}
