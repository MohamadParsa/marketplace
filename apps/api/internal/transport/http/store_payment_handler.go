package httptransport

import (
	"net/http"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) StorePaymentProducts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	surface := identity.SurfaceBackoffice
	if strings.HasPrefix(r.URL.Path, "/seller/") {
		surface = identity.SurfaceSeller
	}
	actor, ok := h.actor(w, r, surface)
	if !ok {
		return
	}
	out, err := h.service.ReadStorePaymentProducts(r.Context(), actor, r.PathValue("id"))
	commerceResult(w, r, out, err)
}

func (h *CommerceHandler) StorePayments(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	surface := identity.SurfaceBackoffice
	if strings.HasPrefix(r.URL.Path, "/seller/") {
		surface = identity.SurfaceSeller
	}
	actor, ok := h.actor(w, r, surface)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if surface == identity.SurfaceSeller && id == "" {
		out, err := h.service.StorePaymentDirectory(r.Context(), actor)
		commerceResult(w, r, out, err)
		return
	}
	if r.Method == http.MethodGet {
		out, err := h.service.ReadStorePayments(r.Context(), actor, id)
		commerceResult(w, r, out, err)
		return
	}
	var in backoffice.StorePaymentInput
	if !commerceBody(w, r, &in) {
		return
	}
	out, err := h.service.SaveStorePayments(r.Context(), actor, id, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, out, err)
}
