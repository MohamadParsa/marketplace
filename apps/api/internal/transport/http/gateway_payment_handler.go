package httptransport

import (
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) PendingGatewayPayments(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r, identity.SurfaceCustomer)
	if !ok {
		return
	}
	data, err := h.service.PendingGatewayPayments(r.Context(), a)
	commerceResult(w, r, data, err)
}

func (h *CommerceHandler) StartGatewayPayment(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r, identity.SurfaceCustomer)
	if !ok {
		return
	}
	var in backoffice.GatewayStartInput
	if !commerceBody(w, r, &in) {
		return
	}
	data, err := h.service.StartGatewayPayment(r.Context(), a, r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, data, err)
}

func (h *CommerceHandler) GatewayCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	query := r.URL.Query()
	provider := r.PathValue("provider")
	tokenKey := "Authority"
	switch provider {
	case "zibal":
		tokenKey = "trackId"
	case "zarinpal":
	default:
		http.NotFound(w, r)
		return
	}
	if len(query["attempt"]) != 1 || len(query[tokenKey]) != 1 {
		http.Redirect(w, r, "/cart?payment=pending", http.StatusSeeOther)
		return
	}
	number, err := h.service.CompleteGatewayPayment(r.Context(), provider, query.Get("attempt"), query.Get(tokenKey))
	if err != nil || number == "" {
		http.Redirect(w, r, "/cart?payment=pending", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/account/orders/"+number+"?payment=returned", http.StatusSeeOther)
}

func (h *CommerceHandler) GatewayDiagnostics(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	result, err := h.service.GatewayDiagnostics(r.Context(), a, r.PathValue("id"), r.PathValue("attempt"))
	commerceResult(w, r, result, err)
}
