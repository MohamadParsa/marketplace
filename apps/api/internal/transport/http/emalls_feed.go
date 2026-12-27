package httptransport

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

const emallsFeedPath = "/emalls/feed/products"
const emallsDefaultPageSize = 50

type emallsFeedRow struct {
	Title       string `json:"title"`
	ID          string `json:"id"`
	Price       int64  `json:"price"`
	OldPrice    int64  `json:"old_price,omitempty"`
	Category    string `json:"category"`
	Image       string `json:"image"`
	Color       string `json:"color,omitempty"`
	Guarantee   string `json:"guarantee,omitempty"`
	IsAvailable bool   `json:"is_available"`
	URL         string `json:"url"`
}

type emallsFeedResponse struct {
	Success     bool            `json:"success"`
	Products    []emallsFeedRow `json:"products"`
	TotalItems  int             `json:"total_items"`
	PagesCount  int             `json:"pages_count"`
	ItemPerPage int             `json:"item_per_page"`
	PageNum     int             `json:"page_num"`
}

func emallsFeedPagination(rawQuery string) (page, pageSize int, ok bool) {
	if len(rawQuery) > 128 {
		return 0, 0, false
	}
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return 0, 0, false
	}
	page, pageSize = 1, emallsDefaultPageSize
	for name, values := range query {
		if len(values) != 1 {
			return 0, 0, false
		}
		number, err := strconv.Atoi(values[0])
		if err != nil || number < 1 || strconv.Itoa(number) != values[0] {
			return 0, 0, false
		}
		switch name {
		case "page":
			page = number
		case "item_per_page":
			pageSize = number
		default:
			return 0, 0, false
		}
	}
	return page, pageSize, pageSize <= backoffice.EmallsFeedMaxPageSize
}

func (h *ProductDetailHandler) EmallsFeed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex")
	page, pageSize, ok := emallsFeedPagination(r.URL.RawQuery)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_feed_pagination")
		return
	}
	seo := h.seo.scoped(r.Context())
	if seo.origin == nil {
		writeError(w, http.StatusServiceUnavailable, "storefront_origin_unavailable")
		return
	}
	data, err := h.service.DiscoverEmallsPage(r.Context(), page, pageSize)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable")
		return
	}

	result := emallsFeedResponse{
		Success: true, Products: make([]emallsFeedRow, 0, len(data.Products)),
		TotalItems: data.TotalItems, PagesCount: data.PagesCount, ItemPerPage: pageSize, PageNum: page,
	}
	for _, product := range data.Products {
		price := product.SalePrice / 10
		row := emallsFeedRow{
			Title: product.Name, ID: discoveryProductID(product.PublicCode, product.URL), Price: price,
			Category: product.LeafCategory, Image: seo.absolute(product.Image), Color: product.Color,
			Guarantee: product.Guarantee, IsAvailable: price > 0, URL: marketplaceCampaignURL(seo.absolute(product.URL), "emalls"),
		}
		if regular := product.RegularPrice / 10; row.IsAvailable && regular > price {
			row.OldPrice = regular
		}
		result.Products = append(result.Products, row)
	}
	if r.Method == http.MethodPost {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
		return
	}

	body, err := json.Marshal(result)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	writeCatalogJSONBody(w, r, body)
}
