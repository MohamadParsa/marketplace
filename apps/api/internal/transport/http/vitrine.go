package httptransport

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type vitrineResolver interface {
	FindPublicVitrine(context.Context, string) (backoffice.Vitrine, error)
}

// Only the Host selected by the storefront ingress is used. An unregistered
// host cannot receive the main storefront when the host directory is enabled.
func VitrineMiddleware(service vitrineResolver, mainHosts string, next http.Handler) http.Handler {
	if strings.TrimSpace(mainHosts) == "" {
		return next
	}
	main := map[string]bool{}
	for _, raw := range strings.Split(mainHosts, ",") {
		if host := backoffice.VitrineHost(raw); host != "" {
			main[host] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := backoffice.VitrineHost(r.Host)
		if r.URL.Path == "/health/live" || r.URL.Path == "/health/ready" {
			next.ServeHTTP(w, r)
			return
		}
		if main[host] {
			site := backoffice.Vitrine{VitrinePublic: backoffice.VitrinePublic{Kind: "main", Name: "چریوا", Theme: "cherriva"}, RequestHost: host}
			next.ServeHTTP(w, r.WithContext(backoffice.WithVitrine(r.Context(), site)))
			return
		}
		site, err := service.FindPublicVitrine(r.Context(), host)
		if errors.Is(err, backoffice.ErrNotFound) || host == "" {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		if err != nil {
			w.Header().Set("Cache-Control", "no-store")
			writeError(w, http.StatusServiceUnavailable, "vitrine_unavailable")
			return
		}
		if site.CanonicalHost != host && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			target := url.URL{Scheme: "https", Host: site.CanonicalHost, Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery}
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, target.String(), http.StatusPermanentRedirect)
			return
		}
		site.RequestHost = host
		next.ServeHTTP(w, r.WithContext(backoffice.WithVitrine(r.Context(), site)))
	})
}

func storefrontVitrine(w http.ResponseWriter, r *http.Request) {
	site := backoffice.VitrineFromContext(r.Context()).VitrinePublic
	if site.ID == "" {
		site = backoffice.VitrinePublic{Kind: "main", Name: "چریوا", Theme: "cherriva"}
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, site)
}
