package httptransport

import (
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) PurchaseAccess(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Authorization")
	user := ""
	if r.Header.Get("Authorization") != "" {
		a, ok := h.actor(w, r, identity.SurfaceCustomer)
		if !ok {
			return
		}
		user = a.ID
	}
	v, e := h.service.ReadPurchaseAccess(r.Context(), user)
	commerceResult(w, r, v, e)
}

func (h *CommerceHandler) PurchasePolicy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	if r.Method == "GET" {
		v, e := h.service.ReadPurchasePolicy(r.Context(), a)
		commerceResult(w, r, v, e)
		return
	}
	var in commerce.PurchasePolicy
	if !commerceBody(w, r, &in) {
		return
	}
	v, e := h.service.SavePurchasePolicy(r.Context(), a, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, v, e)
}
