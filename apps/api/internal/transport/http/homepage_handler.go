package httptransport

import (
	"context"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type HomeHandler struct {
	service *backoffice.Service
	root    string
	seo     StorefrontSEO
	review  bool
}

func NewHomeHandler(s *backoffice.Service, root string, seo StorefrontSEO, review bool) *HomeHandler {
	return &HomeHandler{service: s, root: root, seo: seo, review: review}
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
	seo := h.seo.scoped(r.Context())
	body := string(b)
	if data := seo.home(); data != nil {
		title, description, image := mainHomeTitle, mainHomeDescription, "/brand/cherriva-social.png"
		if seo.vitrine.ID != "" {
			title, description, image = seo.vitrine.Name, "دسته‌ها و کالاهای این ویترین را مرور کنید.", seo.vitrine.LogoURL
		}
		meta := "\n<link rel=\"canonical\" href=\"" + html.EscapeString(seo.absolute("/")) + "\">" + structuredDataTag(data)
		meta += seo.previewTags("/", title, description, image, "website")
		if !h.review && h.seo.isCanonicalHost(r.Host) && r.URL.RequestURI() == "/" {
			body = robotsMeta.ReplaceAllString(body, "")
			meta += "\n" + storefrontIndexMeta
		}
		body = strings.Replace(body, "</head>", meta+"\n</head>", 1)
	}
	if strings.Contains(body, initialContentMarker) {
		view := initialContent{Title: mainHomeTitle, Description: mainHomeDescription}
		if seo.vitrine.ID != "" {
			view.Title = seo.vitrine.Name
			view.Description = "دسته‌ها و کالاهای این ویترین را مرور کنید."
		}
		ctx, cancel := context.WithTimeout(r.Context(), 350*time.Millisecond)
		categories, _ := h.service.PublicNavigation(ctx)
		cancel()
		view.Links = initialCategories(categories)
		body = renderInitialContent(body, view)
	}
	b = []byte(body)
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
	writeCatalogJSONBody(w, r, encoded)
}
