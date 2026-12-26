package httptransport

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMatomoProxyKeepsTrackerSameOriginAndDropsCredentials(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, name := range []string{"Authorization", "Cookie", "Referer", "Origin", "Forwarded", "X-Forwarded-For"} {
			if r.Header.Get(name) != "" {
				t.Errorf("forwarded private request header %s", name)
			}
		}
		w.Header().Set("Set-Cookie", "upstream=private")
		switch r.URL.Path {
		case "/analytics/matomo.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = io.WriteString(w, "/* Matomo test script */")
		case "/analytics/matomo.php":
			if r.Method != http.MethodPost || r.URL.Query().Get("idsite") != "1" {
				t.Errorf("wrong tracking request: %s %s", r.Method, r.URL)
			}
			body, _ := io.ReadAll(r.Body)
			if string(body) != "action_name=Cart&rec=1" {
				t.Errorf("wrong tracking payload %q", body)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected Matomo path %s", r.URL)
		}
	}))
	defer upstream.Close()

	mux := http.NewServeMux()
	registerMatomo(mux, upstream.URL+"/analytics/", false)
	testProxy := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:5197"+path, strings.NewReader(body))
		for _, name := range []string{"Authorization", "Cookie", "Referer", "Origin", "Forwarded", "X-Forwarded-For"} {
			r.Header.Set(name, "private")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Header().Get("Set-Cookie") != "" {
			t.Fatal("proxy copied a Matomo cookie onto the storefront origin")
		}
		return w
	}
	if w := testProxy(http.MethodGet, "/metrics/matomo.js", ""); w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("tracker script HTTP %d", w.Code)
	}
	if w := testProxy(http.MethodPost, "/metrics/matomo.php?idsite=1", "action_name=Cart&rec=1"); w.Code != http.StatusNoContent || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("tracking POST HTTP %d", w.Code)
	}
	if w := testProxy(http.MethodGet, "/metrics/index.php", ""); w.Code != http.StatusNotFound {
		t.Fatalf("Matomo admin leaked with status %d", w.Code)
	}
	r := httptest.NewRequest(http.MethodGet, "http://gold.localhost:5197/metrics/matomo.js", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unexpected vitrine tracker status %d", w.Code)
	}
}
