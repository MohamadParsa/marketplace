package httptransport

import (
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"net/http"
)

func (h *CommerceHandler) GatewayCredentials(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	view, err := h.service.ReadGatewayCredentialsForAdmin(r.Context(), a, r.PathValue("provider"))
	commerceResult(w, r, view, err)
}

func (h *CommerceHandler) TestDigipayConnection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	view, err := h.service.TestDigipayConnection(r.Context(), a)
	commerceResult(w, r, view, err)
}

func (h *CommerceHandler) TestTorobPayConnection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	view, err := h.service.TestTorobPayConnection(r.Context(), a)
	commerceResult(w, r, view, err)
}

func (h *CommerceHandler) GatewaySettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		result, err := h.service.ReadGatewaySettings(r.Context(), a)
		commerceResult(w, r, result, err)
		return
	}
	var in backoffice.GatewaySettingsInput
	if !commerceBody(w, r, &in) {
		return
	}
	result, err := h.service.SaveGatewaySettings(r.Context(), a, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, result, err)
}
