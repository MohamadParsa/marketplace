package httptransport

import (
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) ChangeBaleGroup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	var in backoffice.BaleGroupChange
	if !commerceBody(w, r, &in) {
		return
	}
	raw, err := h.service.ChangeBaleGroup(r.Context(), a, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, raw, err)
}
