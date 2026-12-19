package httptransport

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type FinanceReceivablesHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceReceivablesHandler(service *backoffice.Service, authService *auth.Service) *FinanceReceivablesHandler {
	return &FinanceReceivablesHandler{service: service, auth: authService}
}

func (h *FinanceReceivablesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), financeRequestSurface(r))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch {
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/gateway-contracts":
		contracts, e := h.service.ReadGatewayContracts(r.Context(), session.User)
		if e != nil {
			financeReceivableError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"contracts": contracts})
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/gateway-contracts":
		var input backoffice.GatewayContractInput
		if !decodeFinanceReceivableBody(w, r, &input) {
			return
		}
		contract, e := h.service.CreateGatewayContract(r.Context(), session.User, input)
		if e != nil {
			financeReceivableError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, contract)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/gateway-contracts/preview":
		var input struct {
			backoffice.GatewayContractInput
			ConfirmedAt time.Time `json:"confirmed_at"`
		}
		if !decodeFinanceReceivableBody(w, r, &input) {
			return
		}
		expected, err := h.service.PreviewGatewayContract(r.Context(), session.User, input.GatewayContractInput, input.ConfirmedAt)
		if err != nil {
			financeReceivableError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"expected_at": expected})
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/receivables":
		receivables, e := h.service.ReadGatewayReceivables(r.Context(), session.User)
		if e != nil {
			financeReceivableError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"receivables": receivables})
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/receivables/"+r.PathValue("id")+"/reproject":
		receivable, e := h.service.ReprojectGatewayReceivable(r.Context(), session.User, r.PathValue("id"))
		if e != nil {
			financeReceivableError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, receivable)
	default:
		writeError(w, http.StatusNotFound, "not_found")
	}
}

func decodeFinanceReceivableBody(w http.ResponseWriter, r *http.Request, out any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func financeReceivableError(w http.ResponseWriter, err error) {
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
