package httptransport

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

const (
	sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"
	sitemapPageSize  = 10000
	archivePageSize  = 200
)

type sitemapLocation struct {
	Location string `xml:"loc"`
}

type sitemap struct {
	XMLName   xml.Name
	Namespace string            `xml:"xmlns,attr"`
	URLs      []sitemapLocation `xml:"url,omitempty"`
	Pages     []sitemapLocation `xml:"sitemap,omitempty"`
}

func discoveryPage(r *http.Request, pageSize, total int) (start, end int, valid bool) {
	query := r.URL.Query()
	if r.URL.RawQuery == "" {
		return 0, min(pageSize, total), true
	}
	if len(r.URL.RawQuery) > 24 || len(query) != 1 || len(query["page"]) != 1 {
		return 0, 0, false
	}
	value := query.Get("page")
	page, err := strconv.Atoi(value)
	if err != nil || page < 1 || strconv.Itoa(page) != value || page > max(1, (total+pageSize-1)/pageSize) {
		return 0, 0, false
	}
	start = (page - 1) * pageSize
	return start, min(start+pageSize, total), true
}

func (h *ProductDetailHandler) Sitemap(w http.ResponseWriter, r *http.Request) {
	seo := h.seo.scoped(r.Context())
	if seo.absolute("/") == "" {
		http.Error(w, "Storefront origin unavailable", http.StatusServiceUnavailable)
		return
	}
	products, err := h.service.DiscoverProducts(r.Context())
	if err != nil {
		http.Error(w, "Catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	start, end, valid := discoveryPage(r, sitemapPageSize, len(products))
	if !valid {
		http.NotFound(w, r)
		return
	}

	result := sitemap{XMLName: xml.Name{Local: "urlset"}, Namespace: sitemapNamespace}
	if r.URL.RawQuery == "" && len(products) > sitemapPageSize {
		result.XMLName.Local = "sitemapindex"
		for start, page := 0, 1; start < len(products); start, page = start+sitemapPageSize, page+1 {
			result.Pages = append(result.Pages, sitemapLocation{seo.absolute("/sitemap.xml?page=" + strconv.Itoa(page))})
		}
	} else {
		for _, product := range products[start:end] {
			result.URLs = append(result.URLs, sitemapLocation{seo.absolute(product.URL)})
		}
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = fmt.Fprint(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(result)
}

func (h *ProductDetailHandler) ProductArchive(w http.ResponseWriter, r *http.Request) {
	products, err := h.service.DiscoverProducts(r.Context())
	if err != nil {
		http.Error(w, "Catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	start, end, valid := discoveryPage(r, archivePageSize, len(products))
	if !valid {
		http.NotFound(w, r)
		return
	}
	page := start/archivePageSize + 1
	archiveURL := func(page int) string {
		if page <= 1 {
			return "/products/archive"
		}
		return "/products/archive?page=" + strconv.Itoa(page)
	}

	var out strings.Builder
	out.WriteString("<!doctype html><html lang=\"fa\" dir=\"rtl\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><title>آرشیو محصولات</title>")
	if canonical := h.seo.scoped(r.Context()).absolute(archiveURL(page)); canonical != "" {
		out.WriteString("<link rel=\"canonical\" href=\"" + html.EscapeString(canonical) + "\">")
	}
	if h.review {
		out.WriteString("<meta name=\"robots\" content=\"noindex, nofollow\">")
	}
	out.WriteString("</head><body><main><h1>آرشیو محصولات</h1><p><a href=\"/\">فروشگاه</a> · <a href=\"/sitemap.xml\">سایت‌مپ</a></p>")
	if len(products) == 0 {
		out.WriteString("<p>در حال حاضر محصولی در آرشیو نیست.</p>")
	} else {
		out.WriteString("<ul>")
		for _, product := range products[start:end] {
			out.WriteString("<li><a href=\"" + html.EscapeString(product.URL) + "\">" + html.EscapeString(product.Name) + "</a></li>")
		}
		out.WriteString("</ul>")
	}
	if page > 1 || end < len(products) {
		out.WriteString("<nav aria-label=\"صفحه‌بندی آرشیو\">")
		if page > 1 {
			out.WriteString("<a rel=\"prev\" href=\"" + archiveURL(page-1) + "\">صفحهٔ قبل</a> ")
		}
		if end < len(products) {
			out.WriteString("<a rel=\"next\" href=\"" + archiveURL(page+1) + "\">صفحهٔ بعد</a>")
		}
		out.WriteString("</nav>")
	}
	out.WriteString("</main></body></html>")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = fmt.Fprint(w, out.String())
}

func (h *ProductDetailHandler) Robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	if h.review {
		_, _ = fmt.Fprint(w, "User-agent: *\nDisallow: /\n")
		return
	}
	_, _ = fmt.Fprint(w, "User-agent: *\nAllow: /\n")
	if link := h.seo.scoped(r.Context()).absolute("/sitemap.xml"); link != "" {
		_, _ = fmt.Fprintln(w, "Sitemap: "+link)
	}
}

type productFeedRow struct {
	Title        string `json:"title"`
	Price        *int64 `json:"price"`
	ProductID    string `json:"product_id"`
	PageURL      string `json:"page_url"`
	Availability int    `json:"availability"`
	Off          int    `json:"off"`
	Image        string `json:"image"`
	Category     string `json:"category"`
	Guarantee    string `json:"guarantee"`
}

func (h *ProductDetailHandler) ProductFeed(w http.ResponseWriter, r *http.Request) {
	value := r.PathValue("page")
	page, err := strconv.Atoi(value)
	if err != nil || page < 1 || strconv.Itoa(page) != value || r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "invalid_catalog_page")
		return
	}
	seo := h.seo.scoped(r.Context())
	if seo.origin == nil {
		writeError(w, http.StatusServiceUnavailable, "storefront_origin_unavailable")
		return
	}
	data, err := h.service.DiscoverProductPage(r.Context(), page)
	if errors.Is(err, backoffice.ErrNotFound) {
		writeError(w, http.StatusNotFound, "catalog_page_not_found")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable")
		return
	}
	rows := make([]productFeedRow, 0, len(data.Products))
	for _, product := range data.Products {
		price, off, available := discoveryPricing(product.SalePrice, product.RegularPrice)
		rows = append(rows, productFeedRow{
			Title: product.Name, Price: price, ProductID: discoveryProductID(product.PublicCode, product.URL),
			PageURL: seo.absolute(product.URL), Availability: available, Off: off,
			Image: seo.absolute(product.Image), Category: product.Category, Guarantee: product.Guarantee,
		})
	}
	body, err := json.Marshal(struct {
		TotalPagesCount int              `json:"total_pages_count"`
		Products        []productFeedRow `json:"products"`
	}{data.TotalPages, rows})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	writeCatalogJSONBody(w, r, body)
}

func discoveryProductID(publicCode, path string) string {
	if publicCode != "" {
		return publicCode
	}
	// Legacy products use the public token from the canonical URL.
	return strings.TrimPrefix(path, "/product/")
}

func discoveryPricing(sale, regular int64) (price *int64, off, available int) {
	if sale <= 0 {
		return nil, 0, 0
	}
	regular = max(sale, regular)
	toman := regular / 10
	off = min(99, int(math.Round(100*float64(regular-sale)/float64(regular))))
	return &toman, off, 1
}

func (s StorefrontSEO) iranMarketTags(d backoffice.ProductDetail) string {
	if d.Content.NoIndex {
		return ""
	}
	price, discount, available := "", "0", "0"
	for _, offer := range d.Offers {
		if offer.ID != d.SelectedOfferID || offer.Price == nil || *offer.Price <= 0 ||
			offer.Restricted || !offer.Available || !d.Active {
			continue
		}
		amount, off, inStock := discoveryPricing(*offer.Price, offer.RegularPrice)
		price, discount, available = strconv.FormatInt(*amount, 10), strconv.Itoa(off), strconv.Itoa(inStock)
		break
	}
	images := make([]string, 0, len(d.Gallery))
	for _, path := range d.Gallery {
		if image := s.absolute(path); image != "" {
			images = append(images, image)
		}
	}
	values := [][2]string{
		{"product_title", d.Name}, {"product_price", price}, {"product_id", discoveryProductID(d.PublicCode, d.URL)},
		{"product_available", available}, {"product_off", discount},
		{"product_category", d.DiscoveryCategory()}, {"product_image", strings.Join(images, ",")},
		{"product_guarantee", d.DiscoveryWarranty()},
	}
	var out strings.Builder
	for _, pair := range values {
		out.WriteString("\n<meta property=\"" + pair[0] + "\" content=\"" + html.EscapeString(pair[1]) + "\">")
	}
	return out.String()
}
