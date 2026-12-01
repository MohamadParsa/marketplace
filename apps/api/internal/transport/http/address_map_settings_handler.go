package httptransport

import (
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) AddressMapSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		v, err := h.service.ReadAddressMapSettings(r.Context(), a)
		commerceResult(w, r, v, err)
		return
	}
	var in backoffice.AddressMapSettingsInput
	if !commerceBody(w, r, &in) {
		return
	}
	v, err := h.service.SaveAddressMapSettings(r.Context(), a, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, v, err)
}
