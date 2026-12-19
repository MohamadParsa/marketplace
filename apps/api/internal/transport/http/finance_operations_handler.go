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

type FinanceOperationsHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceOperationsHandler(service *backoffice.Service, authService *auth.Service) *FinanceOperationsHandler {
	return &FinanceOperationsHandler{service: service, auth: authService}
}

func (h *FinanceOperationsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), identity.SurfaceFinance)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var input backoffice.FinanceOperationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	result, err := h.service.IngestFinanceOperation(r.Context(), session.User, input)
	if err != nil {
		switch {
		case errors.Is(err, backoffice.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, backoffice.ErrConflict):
			writeError(w, http.StatusConflict, "operation_conflict")
		case errors.Is(err, backoffice.ErrInvalid), errors.Is(err, backoffice.ErrFinanceOperationSource):
			writeError(w, http.StatusBadRequest, "invalid_finance_operation")
		default:
			writeError(w, http.StatusInternalServerError, "internal_error")
		}
		return
	}
	status := http.StatusAccepted
	if result.Replayed {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}
