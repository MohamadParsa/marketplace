package httptransport

import (
	"encoding/json"
	"errors"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type ProductDetailHandler struct {
	service *backoffice.Service
	root    string
	review  bool
	seo     StorefrontSEO
}

func NewProductDetailHandler(s *backoffice.Service, root string, review bool, seo StorefrontSEO) *ProductDetailHandler {
	return &ProductDetailHandler{s, root, review, seo}
}
func productQuery(r *http.Request) (string, string, bool, error) {
	if len(r.URL.RawQuery) > 1024 {
		return "", "", false, backoffice.ErrInvalid
	}
	q, e := url.ParseQuery(normalizeProductFeedQuery(r.URL.RawQuery))
	if e != nil {
		return "", "", false, backoffice.ErrInvalid
	}
	for k, v := range q {
		if productCampaignParameter(k) {
			for _, value := range v {
				if !productCampaignValue.MatchString(value) {
					return "", "", false, backoffice.ErrInvalid
				}
			}
			continue
		}
		if k == "group" && (len(v) != 1 || v[0] != "1") {
			return "", "", false, backoffice.ErrInvalid
		}
		if (k != "variant" && k != "offer" && k != "group") || len(v) != 1 || v[0] == "" || len(v[0]) > 256 {
			return "", "", false, backoffice.ErrInvalid
		}
	}
	v, err := backoffice.ResolvePublicReference("v", q.Get("variant"))
	if err != nil {
		return "", "", false, err
	}
	o, err := backoffice.ResolvePublicReference("o", q.Get("offer"))
	if err != nil {
		return "", "", false, err
	}
	return v, o, q.Get("group") == "1", nil
}
func productError(w http.ResponseWriter, e error) {
	w.Header().Set("Cache-Control", "no-store")
	if errors.Is(e, backoffice.ErrInvalid) {
		writeError(w, 400, "invalid_product_selection")
	} else if errors.Is(e, backoffice.ErrNotFound) {
		writeError(w, 404, "product_not_found")
	} else if errors.Is(e, backoffice.ErrConflict) {
		writeError(w, 409, "selection_unavailable")
	} else {
		writeError(w, 503, "product_unavailable")
	}
}
func (h *ProductDetailHandler) read(r *http.Request) (backoffice.ProductDetail, error) {
	v, o, group, e := productQuery(r)
	if e != nil {
		return backoffice.ProductDetail{}, e
	}
	return h.service.PublicProduct(r.Context(), r.PathValue("id"), v, o, group)
}
func (h *ProductDetailHandler) Read(w http.ResponseWriter, r *http.Request) {
	d, e := h.read(r)
	if e != nil {
		productError(w, e)
		return
	}
	h.service.RecordCustomerActivity(r.Context(), "product.viewed", d.ID, map[string]any{"product_id": d.ID, "category_id": d.Category.ID})
	writeCatalogJSON(w, r, struct {
		backoffice.ProductDetail
		Robots     string          `json:"robots"`
		Structured *structuredData `json:"structured_data,omitempty"`
	}{d, h.robots(d), h.seo.scoped(r.Context()).product(r.Context(), h.service, d)})
}
func (h *ProductDetailHandler) Selection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var in backoffice.ProductSelectionInput
	if dec.Decode(&in) != nil {
		productError(w, backoffice.ErrInvalid)
		return
	}
	if dec.Decode(new(any)) != io.EOF {
		productError(w, backoffice.ErrInvalid)
		return
	}
	var refErr error
	in.VariantID, refErr = backoffice.ResolvePublicReference("v", in.VariantID)
	if refErr != nil {
		productError(w, refErr)
		return
	}
	in.OfferID, refErr = backoffice.ResolvePublicReference("o", in.OfferID)
	if refErr != nil {
		productError(w, refErr)
		return
	}
	out, e := h.service.ValidateSelection(r.Context(), r.PathValue("id"), in)
	if e != nil {
		productError(w, e)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	b, err := publicCatalogJSON(out)
	if err != nil {
		productError(w, err)
		return
	}
	_, _ = w.Write(b)
}
func (h *ProductDetailHandler) robots(d backoffice.ProductDetail) string {
	index, follow := "index", "follow"
	if h.review || d.Content.NoIndex {
		index = "noindex"
	}
	if h.review || d.Content.NoFollow {
		follow = "nofollow"
	}
	return index + ", " + follow
}

var robotsMeta = regexp.MustCompile(`(?i)<meta\s+name=["']robots["'][^>]*>`)

func (h *ProductDetailHandler) Page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	d, e := h.read(r)
	if e == nil {
		q, _ := url.ParseQuery(normalizeProductFeedQuery(r.URL.RawQuery))
		if q.Has("variant") {
			q.Set("variant", backoffice.PublicReference("v", d.SelectedVariantID))
		}
		if q.Has("offer") {
			q.Set("offer", backoffice.PublicReference("o", d.SelectedOfferID))
		}
		target := d.URL
		if len(q) > 0 {
			target += "?" + q.Encode()
		}
		current := r.URL.Path
		if r.URL.RawQuery != "" {
			current += "?" + r.URL.Query().Encode()
		}
		if current != target {
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return
		}
	}
	status := 200
	if e != nil {
		status = 503
		if errors.Is(e, backoffice.ErrNotFound) {
			status = 404
		}
		if errors.Is(e, backoffice.ErrInvalid) {
			status = 400
		}
		d.Content.SEO.MetaTitle = "محصول در دسترس نیست | Cherriva"
		d.Content.NoIndex = true
		d.Content.NoFollow = true
	}
	b, err := os.ReadFile(filepath.Join(h.root, "index.html"))
	if err != nil {
		http.Error(w, "Storefront build unavailable", 503)
		return
	}
	body := robotsMeta.ReplaceAllString(string(vitrineHTML(r.Context(), b)), "")
	a, z := "<!--cherriva-page-meta:start-->", "<!--cherriva-page-meta:end-->"
	start, end := strings.Index(body, a), strings.Index(body, z)
	if start < 0 || end < start {
		http.Error(w, "Storefront metadata template unavailable", 503)
		return
	}
	site := backoffice.VitrineFromContext(r.Context())
	seo := d.Content.SEO
	seo.MetaTitle = vitrineBrandText(site, seo.MetaTitle)
	seo.MetaDescription = vitrineBrandText(site, seo.MetaDescription)
	meta := "<title>" + html.EscapeString(seo.MetaTitle) + "</title>\n<meta name=\"description\" content=\"" + html.EscapeString(seo.MetaDescription) + "\">\n<meta name=\"keywords\" content=\"" + html.EscapeString(seo.MetaKeywords) + "\">\n<meta name=\"robots\" content=\"" + h.robots(d) + "\">"
	if status == http.StatusOK {
		siteSEO := h.seo.scoped(r.Context())
		canonical := siteSEO.absolute(d.URL)
		if canonical == "" {
			canonical = d.URL
		}
		meta += "\n<link rel=\"canonical\" href=\"" + html.EscapeString(canonical) + "\">"
		image := ""
		if len(d.Gallery) > 0 {
			image = initialPath(d.Gallery[0])
		}
		meta += siteSEO.previewTags(d.URL, seo.MetaTitle, seo.MetaDescription, image, "product")
		meta += structuredDataTag(siteSEO.product(r.Context(), h.service, d))
		meta += siteSEO.iranMarketTags(d)
	}
	body = body[:start] + meta + body[end+len(z):]
	view := initialContent{Title: "این محصول در دسترس نیست."}
	if status == http.StatusOK {
		view = initialProduct(d)
	}
	body = renderInitialContent(body, view)
	w.Header().Add("Vary", "Accept-Encoding")
	writePublicBody(w, status, []byte(body), len(body) >= 1024 && acceptsWorkspaceGzip(r.Header))
}

func (h *ProductDetailHandler) SalesPrices(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	v, o, _, err := productQuery(r)
	if err != nil {
		productError(w, err)
		return
	}
	out, e := h.service.SalesPrices(r.Context(), r.PathValue("id"), v, o)
	if e != nil {
		commerceError(w, e)
		return
	}
	writeCatalogJSON(w, r, out)
}

func (h *ProductDetailHandler) Compare(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(r.URL.RawQuery) > 1600 || len(query["q"]) > 1 {
		productError(w, backoffice.ErrInvalid)
		return
	}
	for key := range query {
		if key != "q" && key != "product" {
			productError(w, backoffice.ErrInvalid)
			return
		}
	}
	result, err := h.service.CompareProducts(r.Context(), query["product"], query.Get("q"))
	if errors.Is(err, backoffice.ErrConflict) {
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusConflict, "comparison_category_mismatch")
		return
	}
	if err != nil {
		productError(w, err)
		return
	}
	writeCatalogJSON(w, r, result)
}
