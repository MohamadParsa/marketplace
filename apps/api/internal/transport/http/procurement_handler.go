package httptransport

import (
	"net/http"
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) Procurement(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	var result any
	var err error
	key := r.Header.Get("Idempotency-Key")
	switch {
	case r.URL.Path == "/backoffice/procurement/missing":
		q := r.URL.Query()
		offset, limit := 0, 30
		if q.Has("offset") {
			offset, err = strconv.Atoi(q.Get("offset"))
		}
		if err == nil && q.Has("limit") {
			limit, err = strconv.Atoi(q.Get("limit"))
		}
		if err != nil {
			commerceResult(w, r, nil, backoffice.ErrInvalid)
			return
		}
		result, err = h.service.MissingOfferCosts(r.Context(), a, backoffice.MissingCostQuery{
			StoreID: q.Get("store_id"), CategoryID: q.Get("category_id"), Active: q.Get("active"), Offset: offset, Limit: limit,
		})
	case r.URL.Path == "/backoffice/procurement/policy":
		var input backoffice.ProcurementToggle
		if !commerceBody(w, r, &input) {
			return
		}
		result, err = h.service.SetProcurementPolicy(r.Context(), a, input, key)
	case r.Method == http.MethodGet:
		result, err = h.service.ReadOrderProcurement(r.Context(), a, r.PathValue("id"))
	default:
		var input backoffice.ProcurementInput
		if !commerceBody(w, r, &input) {
			return
		}
		result, err = h.service.RecordActualSupplyCost(r.Context(), a, r.PathValue("id"), input, key)
	}
	commerceResult(w, r, result, err)
}
