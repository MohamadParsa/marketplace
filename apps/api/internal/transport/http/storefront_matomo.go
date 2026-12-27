package httptransport

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

// registerMatomo exposes only the public tracking endpoints, through the storefront
// origin. The Matomo administration interface and database stay separate.
func registerMatomo(mux *http.ServeMux, upstream string, production bool) {
	target, err := url.Parse(upstream)
	if err != nil || target.Host == "" || target.User != nil || target.RawQuery != "" || target.ForceQuery || target.Fragment != "" {
		return
	}
	if target.Scheme != "https" && (target.Scheme != "http" || (production && localhostMatomo(target.Hostname()))) {
		return
	}
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		TLSHandshakeTimeout:   3 * time.Second,
		ResponseHeaderTimeout: 4 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConnsPerHost:   8,
	}
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
			req.Out.URL.Path = strings.TrimRight(target.Path, "/") + "/" + strings.TrimPrefix(req.In.URL.Path, "/metrics/")
			req.Out.URL.RawPath = ""
			for _, name := range []string{"Authorization", "Cookie", "Referer", "Origin", "X-Real-IP", "True-Client-IP", "CF-Connecting-IP", "X-Client-IP"} {
				req.Out.Header.Del(name)
			}
			// Net/http removes Forwarded and X-Forwarded-* before Rewrite; do not restore them.
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Analytics temporarily unavailable", http.StatusBadGateway)
		},
		ModifyResponse: func(r *http.Response) error {
			r.Header.Del("Set-Cookie")
			r.Header.Del("Location")
			if r.Request.URL.Path == strings.TrimRight(target.Path, "/")+"/matomo.js" && r.StatusCode == http.StatusOK {
				r.Header.Set("Cache-Control", "public, max-age=3600")
			} else {
				r.Header.Set("Cache-Control", "no-store")
			}
			return nil
		},
	}
	serve := func(w http.ResponseWriter, r *http.Request) {
		host := backoffice.VitrineHost(r.Host)
		if (production && host != "www.cherriva.ir" && host != "cherriva.ir") || (!production && !localhostMatomo(host)) {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/metrics/matomo.php" {
			if r.Header.Get("Sec-GPC") == "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			const maxTrackingBody = 128 * 1024
			if r.ContentLength > maxTrackingBody {
				http.Error(w, "Analytics payload too large", http.StatusRequestEntityTooLarge)
				return
			}
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, maxTrackingBody)
			}
		}
		proxy.ServeHTTP(w, r)
	}
	for _, pattern := range []string{"GET /metrics/matomo.js", "GET /metrics/matomo.php", "POST /metrics/matomo.php"} {
		mux.HandleFunc(pattern, serve)
	}
}

func localhostMatomo(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "[::1]"
}
