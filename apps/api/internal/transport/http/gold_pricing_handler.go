package httptransport

import (
	"net/http"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) GoldPricing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	surface := identity.SurfaceBackoffice
	if strings.HasPrefix(r.URL.Path, "/seller/") {
		surface = identity.SurfaceSeller
	}
	actor, ok := h.actor(w, r, surface)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		out, err := h.service.ReadGold(r.Context(), actor, r.URL.Query().Get("product_id"), r.URL.Query().Get("store_id"))
		commerceResult(w, r, out, err)
		return
	}
	var in backoffice.GoldMutation
	if !commerceBody(w, r, &in) {
		return
	}
	out, err := h.service.MutateGold(r.Context(), actor, in)
	commerceResult(w, r, out, err)
}
