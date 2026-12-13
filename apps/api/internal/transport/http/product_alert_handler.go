package httptransport

import (
	"errors"
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) ProductAlert(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := h.actor(w, r, identity.SurfaceCustomer)
	if !ok {
		return
	}
	product, variant := r.PathValue("id"), r.URL.Query().Get("variant")
	if len(product) > 200 || len(variant) > 200 || len(r.URL.Query()["variant"]) > 1 {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	var out backoffice.ProductAlertState
	var err error
	if r.Method == http.MethodGet {
		out, err = h.service.GetProductAlert(r.Context(), a, product, variant)
	} else {
		var in backoffice.ProductAlertChoices
		if !commerceBody(w, r, &in) {
			return
		}
		out, err = h.service.SaveProductAlert(r.Context(), a, product, variant, in)
	}
	switch {
	case errors.Is(err, backoffice.ErrProductEmailUnavailable):
		writeError(w, http.StatusServiceUnavailable, "product_email_unavailable")
	case errors.Is(err, backoffice.ErrProductEmailRequired):
		writeError(w, http.StatusUnprocessableEntity, "product_email_required")
	case errors.Is(err, backoffice.ErrProductEmailRateLimited):
		writeError(w, http.StatusTooManyRequests, "product_email_rate_limited")
	default:
		commerceResult(w, r, out, err)
	}
}

func (h *CommerceHandler) ConfirmProductAlertEmail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	var in struct {
		Token string `json:"token"`
	}
	if !commerceBody(w, r, &in) {
		return
	}
	err := h.service.ConfirmProductAlertEmail(r.Context(), in.Token)
	if errors.Is(err, backoffice.ErrNotFound) || errors.Is(err, backoffice.ErrInvalid) {
		writeError(w, http.StatusNotFound, "product_email_expired")
		return
	}
	commerceResult(w, r, map[string]bool{"confirmed": true}, err)
}
