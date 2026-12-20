package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type vitrineResolver interface {
	FindVitrineByHost(context.Context, string, bool) (backoffice.Vitrine, error)
}

// Only the Host selected by the storefront ingress is used. An unregistered
// host cannot receive the main storefront when the host directory is enabled.
func VitrineMiddleware(service vitrineResolver, mainHosts string, next http.Handler, corsOrigins ...string) http.Handler {
	if strings.TrimSpace(mainHosts) == "" {
		return next
	}
	allowedOrigins := parseCORSOrigins(corsOrigins...)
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
		if r.Method == http.MethodGet && r.URL.Path == "/.well-known/cherriva-vitrine" {
			if origin := r.Header.Get("Origin"); allowedOrigins[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
			}
			w.Header().Set("Cache-Control", "no-store")
			site, err := service.FindVitrineByHost(r.Context(), host, false)
			if err != nil || main[host] || host == "" {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"id": site.ID, "host": host})
			return
		}
		if main[host] {
			site := backoffice.Vitrine{VitrinePublic: backoffice.VitrinePublic{Kind: "main", Name: "چریوا", Theme: "cherriva"}, RequestHost: host}
			next.ServeHTTP(w, r.WithContext(backoffice.WithVitrine(r.Context(), site)))
			return
		}
		site, err := service.FindVitrineByHost(r.Context(), host, true)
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

func parseCORSOrigins(values ...string) map[string]bool {
	allowed := make(map[string]bool)
	for _, raw := range values {
		for _, origin := range strings.Split(raw, ",") {
			if origin = strings.TrimSpace(origin); origin != "" {
				allowed[origin] = true
			}
		}
	}
	return allowed
}

func storefrontVitrine(w http.ResponseWriter, r *http.Request) {
	site := backoffice.VitrineFromContext(r.Context()).VitrinePublic
	if site.ID == "" {
		site = backoffice.VitrinePublic{Kind: "main", Name: "چریوا", Theme: "cherriva"}
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, site)
}

func vitrineBrandText(site backoffice.Vitrine, text string) string {
	if site.Kind != backoffice.VitrineSeller {
		return text
	}
	return strings.NewReplacer("چریوا", site.Name, "Cherriva", site.Name).Replace(text)
}

func vitrineHTML(ctx context.Context, body []byte) []byte {
	site := backoffice.VitrineFromContext(ctx)
	if site.ID == "" {
		return body
	}
	payload, _ := json.Marshal(site.VitrinePublic)
	page := string(body)
	if site.Kind == backoffice.VitrineSeller {
		const start = "<!--cherriva-page-meta:start-->"
		const end = "<!--cherriva-page-meta:end-->"
		if prefix, tail, found := strings.Cut(page, start); found {
			if meta, suffix, found := strings.Cut(tail, end); found {
				brand := html.EscapeString(site.Name)
				meta = strings.NewReplacer("چریوا", brand, "Cherriva", brand).Replace(meta)
				page = prefix + start + meta + end + suffix
			}
		}
	}
	return []byte(strings.Replace(page, "</head>", `<script type="application/json" id="initial-vitrine">`+string(payload)+"</script>\n</head>", 1))
}
