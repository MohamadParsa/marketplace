package httptransport

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceInternalCommissionsHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceInternalCommissionsHandler(service *backoffice.Service, authService *auth.Service) *FinanceInternalCommissionsHandler {
	return &FinanceInternalCommissionsHandler{service: service, auth: authService}
}

func (h *FinanceInternalCommissionsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), identity.SurfaceFinance)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/finance/internal-commission-rates":
		rates, e := h.service.ReadInternalCommissionRates(r.Context(), session.User)
		if e != nil {
			financeInternalCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rates": rates})
	case r.Method == http.MethodPost && r.URL.Path == "/finance/internal-commission-rates":
		var input backoffice.FinanceInternalCommissionRateInput
		if !decodeFinanceInternalCommissionBody(w, r, &input) {
			return
		}
		rate, e := h.service.CreateInternalCommissionRate(r.Context(), session.User, input)
		if e != nil {
			financeInternalCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, rate)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/internal-commission-assignments":
		var input backoffice.FinanceInternalCommissionAssignmentInput
		if !decodeFinanceInternalCommissionBody(w, r, &input) {
			return
		}
		assignment, e := h.service.CreateInternalCommissionAssignment(r.Context(), session.User, input)
		if e != nil {
			financeInternalCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, assignment)
	case r.Method == http.MethodGet && r.URL.Path == "/finance/internal-commissions":
		view, e := h.service.ReadFinanceInternalCommissions(r.Context(), session.User)
		if e != nil {
			financeInternalCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/internal-commissions/calculate":
		var input backoffice.FinanceInternalCommissionCalculationInput
		if !decodeFinanceInternalCommissionBody(w, r, &input) {
			return
		}
		result, e := h.service.CalculateInternalCommission(r.Context(), session.User, input)
		if e != nil {
			financeInternalCommissionError(w, e)
			return
		}
		status := http.StatusAccepted
		if result.Replayed {
			status = http.StatusOK
		}
		writeJSON(w, status, result)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/internal-commissions/adjustments":
		var input backoffice.FinanceInternalCommissionAdjustmentInput
		if !decodeFinanceInternalCommissionBody(w, r, &input) {
			return
		}
		adjustment, e := h.service.RecordInternalCommissionAdjustment(r.Context(), session.User, input)
		if e != nil {
			financeInternalCommissionError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, adjustment)
	default:
		writeError(w, http.StatusNotFound, "not_found")
	}
}

func decodeFinanceInternalCommissionBody(w http.ResponseWriter, r *http.Request, out any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func financeInternalCommissionError(w http.ResponseWriter, err error) {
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
