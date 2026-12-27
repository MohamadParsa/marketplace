package httptransport

import (
	"net/http"
	"net/url"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const gatewaySessionCookie = "cherriva-payment-return"
const gatewaySessionPath = "/storefront/payments/session"

func (h *CommerceHandler) paymentSessionCookie(r *http.Request, token string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: gatewaySessionCookie, Value: token, Path: gatewaySessionPath,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || h.service.GatewaySessionCookieSecure(r.Host), MaxAge: maxAge}
}

func (h *CommerceHandler) RestoreGatewaySession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	cookie, err := r.Cookie(gatewaySessionCookie)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	http.SetCookie(w, h.paymentSessionCookie(r, "", -1))
	session, err := h.auth.Authenticate(r.Context(), cookie.Value, identity.SurfaceCustomer)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": session.Token})
}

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
	in.RequestHost = r.Host
	data, err := h.service.StartGatewayPayment(r.Context(), a, r.PathValue("id"), in, r.Header.Get("Idempotency-Key"))
	h.gatewayStartResponse(w, r, data, err)
}

func (h *CommerceHandler) StartWalletGatewayPayment(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r, identity.SurfaceCustomer)
	if !ok {
		return
	}
	var in backoffice.WalletGatewayStartInput
	if !commerceBody(w, r, &in) {
		return
	}
	in.RequestHost = r.Host
	data, err := h.service.StartWalletGatewayPayment(r.Context(), actor, in, r.Header.Get("Idempotency-Key"))
	h.gatewayStartResponse(w, r, data, err)
}

func (h *CommerceHandler) gatewayStartResponse(w http.ResponseWriter, r *http.Request, data backoffice.GatewayStartResult, err error) {
	if err == nil && data.RedirectURL != "" {
		http.SetCookie(w, h.paymentSessionCookie(r, bearer(r.Header.Get("Authorization")), commerce.ReservationMinutes*60))
	}
	commerceResult(w, r, data, err)
}

func (h *CommerceHandler) OrderPaymentResult(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := h.actor(w, r, identity.SurfaceCustomer)
	if !ok {
		return
	}
	result, err := h.service.ReadOrderPaymentResult(r.Context(), actor, r.PathValue("number"), r.PathValue("attempt"))
	commerceResult(w, r, result, err)
}

func (h *CommerceHandler) redirectToOrderPaymentResult(w http.ResponseWriter, r *http.Request, target backoffice.GatewayReturn, attempt string) {
	query := url.Values{"payment": {attempt}}
	path := "/checkout/payment-result/" + target.OrderNumber + "?" + query.Encode()
	http.Redirect(w, r, h.gatewayReturnTarget(r, target.VitrineID, path), http.StatusSeeOther)
}

func (h *CommerceHandler) gatewayReturnTarget(r *http.Request, id, path string) string {
	if host := h.service.GatewayReturnHost(r.Context(), id); host != "" {
		return "https://" + host + path
	}
	return path
}

func (h *CommerceHandler) GatewayCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	query := r.URL.Query()
	provider := r.PathValue("provider")
	tokenKey := "Authority"
	switch provider {
	case "digipay":
		h.DigipayCallback(w, r)
		return
	case "zibal":
		tokenKey = "trackId"
	case "zarinpal":
	case "carbon":
		tokenKey = "token"
		if len(query["status"]) != 1 || query.Get("status") == "" {
			http.Redirect(w, r, "/cart?payment=pending", http.StatusSeeOther)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	if len(query["attempt"]) != 1 || len(query[tokenKey]) != 1 {
		http.Redirect(w, r, "/cart?payment=pending", http.StatusSeeOther)
		return
	}
	if provider == "zibal" {
		h.service.RecordZibalBrowserReturn(r.Context(), query.Get("attempt"), query.Get(tokenKey), query.Get("status"), query.Get("success"))
	}
	var target backoffice.GatewayReturn
	var err error
	if provider == "carbon" {
		target, err = h.service.RecordCarbonCallback(r.Context(), query.Get("attempt"), query.Get(tokenKey), query.Get("status"), r.Host)
	} else {
		target, err = h.service.CompleteGatewayPayment(r.Context(), provider, query.Get("attempt"), query.Get(tokenKey))
	}
	if target.OrderNumber == "" && target.WalletAttemptID == "" {
		http.Redirect(w, r, "/cart?payment=pending", http.StatusSeeOther)
		return
	}
	result := target.Outcome
	if result == "" {
		result = "returned"
	}
	if err != nil {
		result = "verification-error"
	}
	if target.WalletAttemptID != "" {
		query := url.Values{"payment": {result}, "attempt": {target.WalletAttemptID}}
		http.Redirect(w, r, h.gatewayReturnTarget(r, target.VitrineID, "/wallet?"+query.Encode()), http.StatusSeeOther)
		return
	}
	h.redirectToOrderPaymentResult(w, r, target, query.Get("attempt"))
}

func (h *CommerceHandler) GatewayDiagnostics(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	result, err := h.service.GatewayDiagnostics(r.Context(), a, r.PathValue("id"), r.PathValue("attempt"))
	commerceResult(w, r, result, err)
}

func (h *CommerceHandler) OrderPaymentFlow(w http.ResponseWriter, r *http.Request) {
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	data, err := h.service.OrderPaymentFlow(r.Context(), a, r.PathValue("id"))
	commerceResult(w, r, data, err)
}
