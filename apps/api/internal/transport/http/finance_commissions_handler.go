package httptransport

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
)

type FinanceCommissionsHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceCommissionsHandler(service *backoffice.Service, authService *auth.Service) *FinanceCommissionsHandler {
	return &FinanceCommissionsHandler{service: service, auth: authService}
}

func (h *FinanceCommissionsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), financeRequestSurface(r))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch {
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/commission-profiles":
		view, err := h.service.ReadFinanceCommissionProfiles(r.Context(), session.User)
		if err != nil {
			financeCommissionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/commission-items/"+r.PathValue("id")+"/delete":
		if err := h.service.DeleteUnusedFinanceCommissionItem(r.Context(), session.User, r.PathValue("id")); err != nil {
			financeCommissionError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/commission-items":
		var input finance.CommissionItem
		if !decodeFinanceCommissionBody(w, r, &input) {
			return
		}
		item, err := h.service.SaveFinanceCommissionItem(r.Context(), session.User, input)
		if err != nil {
			financeCommissionError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, item)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/commission-profiles":
		var input backoffice.FinanceCommissionProfileInput
		if !decodeFinanceCommissionBody(w, r, &input) {
			return
		}
		profile, err := h.service.SaveFinanceCommissionProfile(r.Context(), session.User, input)
		if err != nil {
			financeCommissionError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, profile)
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/commission-rates":
		rates, e := h.service.ReadCommissionRates(r.Context(), session.User)
		if e != nil {
			financeCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rates": rates})
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/commission-rates":
		var input backoffice.FinanceCommissionRateInput
		if !decodeFinanceCommissionBody(w, r, &input) {
			return
		}
		rate, e := h.service.CreateCommissionRate(r.Context(), session.User, input)
		if e != nil {
			financeCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, rate)
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/commissions":
		view, e := h.service.ReadFinanceCommissions(r.Context(), session.User)
		if e != nil {
			financeCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/commissions/calculate":
		var input backoffice.FinanceCommissionCalculationInput
		if !decodeFinanceCommissionBody(w, r, &input) {
			return
		}
		result, e := h.service.CalculateCommission(r.Context(), session.User, input)
		if e != nil {
			financeCommissionError(w, e)
			return
		}
		status := http.StatusAccepted
		if result.Replayed {
			status = http.StatusOK
		}
		writeJSON(w, status, result)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/commissions/adjustments":
		var input backoffice.FinanceCommissionAdjustmentInput
		if !decodeFinanceCommissionBody(w, r, &input) {
			return
		}
		adjustment, e := h.service.RecordCommissionAdjustment(r.Context(), session.User, input)
		if e != nil {
			financeCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, adjustment)
	default:
		writeError(w, http.StatusNotFound, "not_found")
	}
}

func decodeFinanceCommissionBody(w http.ResponseWriter, r *http.Request, out any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func financeCommissionError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, backoffice.ErrForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.Is(err, backoffice.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, backoffice.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, backoffice.ErrConflict):
		status, code = http.StatusConflict, "state_conflict"
	}
	writeError(w, status, code)
}
