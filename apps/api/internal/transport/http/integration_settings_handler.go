package httptransport

import (
	"errors"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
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

func (h *CommerceHandler) OrderSMSTemplates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	if r.Method == "GET" {
		v, err := h.service.ReadOrderSMSTemplates(r.Context(), a)
		commerceResult(w, r, v, err)
		return
	}
	var in backoffice.OrderSMSTemplateInput
	if !commerceBody(w, r, &in) {
		return
	}
	v, err := h.service.SaveOrderSMSTemplate(r.Context(), a, in, r.Header.Get("Idempotency-Key"))
	if errors.Is(err, backoffice.ErrSMSTemplate) {
		writeError(w, http.StatusBadRequest, "invalid_sms_template")
		return
	}
	commerceResult(w, r, v, err)
}

func (h *CommerceHandler) SMSSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		v, err := h.service.ReadSMSSettings(r.Context(), a)
		commerceResult(w, r, v, err)
		return
	}
	var in backoffice.SMSSettingsInput
	if !commerceBody(w, r, &in) {
		return
	}
	v, err := h.service.SaveSMSSettings(r.Context(), a, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, v, err)
}

func (h *CommerceHandler) StoreOrderAlerts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	actor, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	storeID := r.PathValue("id")
	if r.Method == http.MethodGet {
		view, err := h.service.ReadStoreOrderAlerts(r.Context(), actor, storeID)
		commerceResult(w, r, view, err)
		return
	}
	var in commerce.StoreOrderAlertSettings
	if !commerceBody(w, r, &in) {
		return
	}
	out, err := h.service.SaveStoreOrderAlerts(r.Context(), actor, storeID, in, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, out, err)
}

func (h *CommerceHandler) TorobFeedSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	actor, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		view, err := h.service.ReadTorobFeedSettings(r.Context(), actor)
		commerceResult(w, r, view, err)
		return
	}
	var input commerce.TorobFeedSettings
	if !commerceBody(w, r, &input) {
		return
	}
	result, err := h.service.SaveTorobFeedSettings(r.Context(), actor, input, r.Header.Get("Idempotency-Key"))
	commerceResult(w, r, result, err)
}
