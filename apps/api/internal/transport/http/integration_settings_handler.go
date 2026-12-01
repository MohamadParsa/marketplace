package httptransport

import (
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"net/http"
)

func (h *CommerceHandler) IntegrationSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	if r.Method == "GET" {
		v, e := h.service.ReadIntegrationSettings(r.Context(), a)
		commerceResult(w, r, v, e)
		return
	}
	var in backoffice.IntegrationSettingsInput
	if !commerceBody(w, r, &in) {
		return
	}
	v, e := h.service.SaveIntegrationSettings(r.Context(), a, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, v, e)
}
