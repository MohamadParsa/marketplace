package httptransport

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type ListingHandler struct {
	service *backoffice.Service
	root    string
	seo     StorefrontSEO
	review  bool
}

func NewListingHandler(s *backoffice.Service, root string, seo StorefrontSEO, review bool) *ListingHandler {
	return &ListingHandler{service: s, root: root, seo: seo, review: review}
}

// Listing paths are publicly registered only on the storefront. Internal seller
// endpoints keep their more-specific registration and no-store policy.
func pathListingValues(r *http.Request) (url.Values, error) {
	out := url.Values{}
	path := r.URL.Path
	if !(strings.HasPrefix(path, "/category/") || strings.HasPrefix(path, "/brand/") || strings.HasPrefix(path, "/seller/")) {
		return out, nil
	}
	escaped := strings.ToLower(r.URL.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return nil, backoffice.ErrNotFound
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(path, "/"), "/"), "/")
	if len(parts) < 2 || len(parts) > 6 || len(parts)%2 != 0 {
		return nil, backoffice.ErrNotFound
	}
	order := map[string]int{"category": 1, "brand": 2, "seller": 3}
	last := 0
	for i := 0; i < len(parts); i += 2 {
		k, v := parts[i], parts[i+1]
		if order[k] <= last || v == "" || len(v) > 128 {
			return nil, backoffice.ErrNotFound
		}
		if k == "brand" && !backoffice.ValidListingFacetSlug(v) || k == "seller" && !backoffice.ValidPublicSellerSlug(v) {
			return nil, backoffice.ErrNotFound
		}
		last = order[k]
		out.Set(k, v)
	}
	return out, nil
}

func listingQuery(r *http.Request) (backoffice.ListingQuery, error) {
	if len(r.URL.RawQuery) > 4096 {
		return backoffice.ListingQuery{}, backoffice.ErrListingQuery
	}
	v, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return backoffice.ListingQuery{}, backoffice.ErrListingQuery
	}
	path, e := pathListingValues(r)
	if e != nil {
		return backoffice.ListingQuery{}, e
	}
	for key, part := range path {
		if len(v[key]) > 0 && (len(v[key]) != 1 || v.Get(key) != part[0]) {
			return backoffice.ListingQuery{}, backoffice.ErrListingQuery
		}
		v.Set(key, part[0])
	}
	if r.URL.Path == "/offers" {
		v.Set("special", "1")
	}
	clean := url.Values{}
	for key, values := range v {
		k := key
		if strings.HasPrefix(k, "attr.") {
			id, err := backoffice.ResolvePublicReference("a", strings.TrimPrefix(k, "attr."))
			if err != nil {
				return backoffice.ListingQuery{}, backoffice.ErrListingQuery
			}
			k = "attr." + id
		}
		if _, exists := clean[k]; exists {
			return backoffice.ListingQuery{}, backoffice.ErrListingQuery
		}
		if key == "category" {
			for i, value := range values {
				id, err := backoffice.ResolvePublicReference("c", value)
				if err != nil {
					return backoffice.ListingQuery{}, backoffice.ErrListingQuery
				}
				values[i] = id
			}
		}
		clean[k] = values
	}
	return backoffice.ParseListingQuery(clean)
}
func listingError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, backoffice.ErrListingQuery):
		writeError(w, 400, "invalid_listing_query")
	case errors.Is(e, backoffice.ErrNotFound):
		writeError(w, 404, "category_not_found")
	default:
		writeError(w, 503, "catalog_unavailable")
	}
}
func writeCatalogJSON(w http.ResponseWriter, r *http.Request, data any) {
	b, e := publicCatalogJSON(data)
	if e != nil {
		writeError(w, 500, "internal_error")
		return
	}
	writeCatalogJSONBody(w, r, b)
}

func writeCatalogJSONBody(w http.ResponseWriter, r *http.Request, b []byte) {
	sum := sha256.Sum256(b)
	compressed := len(b) >= 1024 && acceptsWorkspaceGzip(r.Header)
	etag := hex.EncodeToString(sum[:])
	if compressed {
		etag += "-gzip"
	}
	tag := "\"" + etag + "\""
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, no-cache")
	w.Header().Add("Vary", "Accept-Encoding")
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(304)
		return
	}
	writePublicBody(w, http.StatusOK, b, compressed)
}
func (h *ListingHandler) Read(w http.ResponseWriter, r *http.Request) {
	q, e := listingQuery(r)
	if e != nil {
		listingError(w, e)
		return
	}
	data, e := h.service.PublicListing(r.Context(), q)
	if e != nil {
		listingError(w, e)
		return
	}
	if q.Q != "" {
		h.service.RecordCustomerActivity(r.Context(), "search.completed", "", map[string]any{"category_id": q.CategoryID, "result_count": data.Total})
	}
	writeCatalogJSON(w, r, struct {
		backoffice.ListingResult
		Structured *structuredData `json:"structured_data,omitempty"`
	}{data, h.seo.scoped(r.Context()).listing(q, data)})
}
func (h *ListingHandler) Suggest(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.RawQuery) > 1024 {
		listingError(w, backoffice.ErrListingQuery)
		return
	}
	v, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(v) != 1 || len(v["q"]) != 1 {
		listingError(w, backoffice.ErrListingQuery)
		return
	}
	data, e := h.service.Suggestions(r.Context(), v.Get("q"))
	if e != nil {
		listingError(w, e)
		return
	}
	writeCatalogJSON(w, r, data)
}

// Page serves the same React build with metadata in the initial HTML response.
// It is enabled only on an explicitly configured storefront web surface.
func (h *ListingHandler) Page(w http.ResponseWriter, r *http.Request) {
	// Existing static files under /brand/ are not landing-page slugs.
	if name, ok := strings.CutPrefix(r.URL.Path, "/brand/"); ok && name == filepath.Base(name) && strings.Contains(name, ".") {
		path := filepath.Join(h.root, "brand", name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			http.ServeFile(w, r, path)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	q, e := listingQuery(r)
	status := 200
	var data backoffice.ListingResult
	if e == nil {
		data, e = h.service.PublicListing(r.Context(), q)
	}
	if e == nil && data.CanonicalURL != "" {
		original := r.URL.Query()
		v := r.URL.Query()
		if data.Category != nil {
			v.Del("category")
		}
		for k, options := range map[string][]backoffice.ListingFacetOption{"brand": data.SelectedBrands, "seller": data.SelectedSellers} {
			if len(options) > 0 {
				v.Del(k)
			}
			if len(options) > 1 {
				for _, opt := range options {
					v.Add(k, opt.Slug)
				}
			}
		}
		if r.URL.Path == "/offers" {
			v.Set("special", "1")
		}
		if r.URL.EscapedPath() != data.CanonicalURL || original.Encode() != v.Encode() {
			target := data.CanonicalURL
			if len(v) > 0 {
				target += "?" + v.Encode()
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
	}
	if e != nil {
		status = 503
		if errors.Is(e, backoffice.ErrListingQuery) {
			status = 400
		}
		if errors.Is(e, backoffice.ErrNotFound) {
			status = 404
		}
		data.SEO.MetaTitle = "صفحه در دسترس نیست | Cherriva"
	}
	b, readErr := os.ReadFile(filepath.Join(h.root, "index.html"))
	if readErr != nil {
		http.Error(w, "Storefront build unavailable", 503)
		return
	}
	marker := "<!--cherriva-page-meta:start-->"
	endMarker := "<!--cherriva-page-meta:end-->"
	if !strings.Contains(string(b), marker) || !strings.Contains(string(b), endMarker) {
		http.Error(w, "Storefront metadata template unavailable", 503)
		return
	}
	site := backoffice.VitrineFromContext(r.Context())
	canonical := canonicalListingPath(data)
	isIndexable := !h.review && h.seo.isCanonicalHost(r.Host) && status == http.StatusOK &&
		data.Category != nil && len(data.SelectedBrands) == 0 && len(data.SelectedSellers) == 0 &&
		r.URL.RequestURI() == canonical && (data.Page == 1 || data.Page <= data.TotalPages)
	template := string(vitrineHTML(r.Context(), b))
	meta := "<title>" + html.EscapeString(vitrineBrandText(site, data.SEO.MetaTitle)) + "</title>\n<meta name=\"description\" content=\"" + html.EscapeString(vitrineBrandText(site, data.SEO.MetaDescription)) + "\">\n<meta name=\"keywords\" content=\"" + html.EscapeString(data.SEO.MetaKeywords) + "\">"
	if status == http.StatusOK && data.CanonicalURL != "" {
		if isIndexable {
			canonical = h.seo.absolute(canonical)
		}
		meta += "\n<link rel=\"canonical\" href=\"" + html.EscapeString(canonical) + "\">"
		pageSEO := h.seo.scoped(r.Context())
		if !filteredListing(q) {
			image := ""
			for _, card := range data.Products {
				if image = initialPath(card.ImageURL); image != "" {
					break
				}
			}
			meta += pageSEO.previewTags(canonicalListingPath(data), vitrineBrandText(site, data.SEO.MetaTitle), vitrineBrandText(site, data.SEO.MetaDescription), image, "website")
		}
		meta += structuredDataTag(pageSEO.listing(q, data))
	}
	if isIndexable {
		template = robotsMeta.ReplaceAllString(template, "")
		meta += "\n" + storefrontIndexMeta
	} else if !robotsMeta.MatchString(template) && (status != http.StatusOK || filteredListing(q)) {
		meta += "\n<meta name=\"robots\" content=\"noindex,follow\">"
	}
	start := strings.Index(template, marker)
	end := strings.Index(template, endMarker)
	if end < start {
		http.Error(w, "Invalid storefront template", 503)
		return
	}
	body := template[:start] + meta + template[end+len(endMarker):]
	if status == http.StatusOK {
		body = renderInitialContent(body, initialListing(data))
	} else {
		body = renderInitialContent(body, initialContent{Title: "این صفحهٔ محصولات در دسترس نیست."})
	}
	if status == http.StatusOK && q.Q == "" {
		if initial, err := publicCatalogJSON(data); err == nil {
			// json.Marshal escapes HTML before the data enters the script element.
			payload := `<script type="application/json" id="initial-listing" data-url="` +
				html.EscapeString(r.URL.RequestURI()) + `">` + string(initial) + `</script>`
			body = strings.Replace(body, "</body>", payload+"</body>", 1)
		}
	}
	w.Header().Add("Vary", "Accept-Encoding")
	writePublicBody(w, status, []byte(body), len(body) >= 1024 && acceptsWorkspaceGzip(r.Header))
}

func (h *ListingHandler) Navigation(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		listingError(w, backoffice.ErrListingQuery)
		return
	}
	rows, e := h.service.PublicNavigation(r.Context())
	if e != nil {
		listingError(w, e)
		return
	}
	writeCatalogJSON(w, r, rows)
}
