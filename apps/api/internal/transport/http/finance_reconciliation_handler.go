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

type FinanceReconciliationHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceReconciliationHandler(service *backoffice.Service, authService *auth.Service) *FinanceReconciliationHandler {
	return &FinanceReconciliationHandler{service: service, auth: authService}
}

func (h *FinanceReconciliationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), identity.SurfaceFinance)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/finance/reconciliation":
		view, e := h.service.ReadFinanceReconciliation(r.Context(), session.User)
		if e != nil {
			financeReconciliationError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case r.Method == http.MethodGet && r.URL.Path == "/finance/reconciliation/suggestions":
		suggestions, e := h.service.SuggestFinanceMatches(r.Context(), session.User)
		if e != nil {
			financeReconciliationError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": suggestions})
	case r.Method == http.MethodPost && r.URL.Path == "/finance/reconciliation/allocate":
		var input backoffice.FinanceAllocationInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF {
			writeError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		allocation, e := h.service.AllocateFinanceMatch(r.Context(), session.User, input)
		if e != nil {
			financeReconciliationError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, allocation)
	default:
		writeError(w, http.StatusNotFound, "not_found")
	}
}

func financeReconciliationError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, backoffice.ErrForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.Is(err, backoffice.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, backoffice.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, backoffice.ErrConflict):
		status, code = http.StatusConflict, "allocation_conflict"
	}
	writeError(w, status, code)
}
