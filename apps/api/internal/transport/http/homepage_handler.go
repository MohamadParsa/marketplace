package httptransport

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type HomeHandler struct {
	service *backoffice.Service
	root    string
	seo     StorefrontSEO
}

func NewHomeHandler(s *backoffice.Service, root string, seo StorefrontSEO) *HomeHandler {
	return &HomeHandler{service: s, root: root, seo: seo}
}

// Like the static storefront shell, the homepage remains available during a
// catalog outage. The organization identity does not require a catalog read.
func (h *HomeHandler) Page(w http.ResponseWriter, r *http.Request) {
	b, err := os.ReadFile(filepath.Join(h.root, "index.html"))
	if err != nil {
		http.Error(w, "Storefront build unavailable", http.StatusServiceUnavailable)
		return
	}
	b = vitrineHTML(r.Context(), b)
	if data := h.seo.scoped(r.Context()).home(); data != nil {
		meta := "\n<link rel=\"canonical\" href=\"" + html.EscapeString(h.seo.scoped(r.Context()).absolute("/")) + "\">" + structuredDataTag(data)
		b = []byte(strings.Replace(string(b), "</head>", meta+"\n</head>", 1))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Add("Vary", "Accept-Encoding")
	writePublicBody(w, http.StatusOK, b, len(b) >= 1024 && acceptsWorkspaceGzip(r.Header))
}

func (h *HomeHandler) Read(w http.ResponseWriter, r *http.Request) {
	data, err := h.service.PublicHome(r.Context())
	if err != nil {
		writeError(w, 503, "catalog_unavailable")
		return
	}
	encoded, err := publicCatalogJSON(struct {
		backoffice.HomePage
		Structured   *structuredData `json:"structured_data,omitempty"`
		CanonicalURL string          `json:"canonical_url,omitempty"`
	}{data, h.seo.scoped(r.Context()).home(), h.seo.scoped(r.Context()).absolute("/")})
	if err != nil {
		writeError(w, 500, "internal_error")
		return
	}
	sum := sha256.Sum256(encoded)
	tag := "\"" + hex.EncodeToString(sum[:]) + "\""
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "public, no-cache")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(200)
	_, _ = w.Write(encoded)
}
