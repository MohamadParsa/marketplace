package httptransport

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func (h *ListingHandler) ProductRecommendations(w http.ResponseWriter, r *http.Request) {
	products, err := h.service.ProductRecommendations(r.Context(), r.PathValue("id"))
	if errors.Is(err, backoffice.ErrNotFound) {
		writeError(w, 404, "product_not_found")
		return
	}
	if err != nil {
		writeError(w, 503, "catalog_unavailable")
		return
	}
	writeCatalogJSON(w, r, map[string]any{"products": products})
}

func (h *ListingHandler) CartRecommendations(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		ProductIDs []string `json:"product_ids"`
		ExcludeIDs []string `json:"exclude_ids"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 48<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&in) != nil || decoder.Decode(new(any)) != io.EOF ||
		len(in.ProductIDs) > backoffice.MaxRecommendationCartProducts || len(in.ExcludeIDs) > backoffice.MaxRecommendationCartProducts {
		writeError(w, 400, "invalid_recommendation_request")
		return
	}
	for _, ids := range [][]string{in.ProductIDs, in.ExcludeIDs} {
		for i, id := range ids {
			decoded, err := backoffice.ResolvePublicReference("p", id)
			if err != nil || decoded == "" || len(decoded) > 128 {
				writeError(w, 400, "invalid_catalog_reference")
				return
			}
			ids[i] = decoded
		}
	}
	products, err := h.service.CartRecommendations(r.Context(), in.ProductIDs, in.ExcludeIDs)
	if err != nil {
		writeError(w, 503, "catalog_unavailable")
		return
	}
	commerceResult(w, r, map[string]any{"products": products}, nil)
}
