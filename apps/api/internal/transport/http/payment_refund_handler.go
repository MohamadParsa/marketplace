package httptransport

import (
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) PaymentRefund(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if r.Method == http.MethodGet {
		preview, err := h.service.ReadPaymentRefund(r.Context(), a, id)
		commerceResult(w, r, preview, err)
		return
	}
	var in backoffice.PaymentRefundInput
	if !commerceBody(w, r, &in) {
		return
	}
	result, err := h.service.StartPaymentRefund(r.Context(), a, id, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, result, err)
}

func (h *CommerceHandler) CheckPaymentRefund(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	result, err := h.service.CheckPaymentRefund(r.Context(), a, r.PathValue("id"), r.PathValue("refund"))
	commerceResult(w, r, result, err)
}
