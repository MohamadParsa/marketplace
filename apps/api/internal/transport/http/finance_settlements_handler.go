package httptransport

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

type FinanceSettlementsHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceSettlementsHandler(service *backoffice.Service, authService *auth.Service) *FinanceSettlementsHandler {
	return &FinanceSettlementsHandler{service: service, auth: authService}
}

func (h *FinanceSettlementsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), financeRequestSurface(r))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch {
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/directory":
		directory, err := h.service.ReadFinanceDirectory(r.Context(), session.User)
		if err != nil {
			financeSettlementError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, directory)
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/seller-policies":
		policies, err := h.service.ReadFinanceSellerPolicies(r.Context(), session.User)
		if err != nil {
			financeSettlementError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"policies": policies})
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/seller-policies":
		var input backoffice.FinanceSellerPolicyInput
		if !decodeFinanceSettlementBody(w, r, &input) {
			return
		}
		policy, err := h.service.SetFinanceSellerPolicy(r.Context(), session.User, input)
		if err != nil {
			financeSettlementError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, policy)
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/settlements":
		view, e := h.service.ReadFinanceSettlements(r.Context(), session.User)
		if e != nil {
			financeSettlementError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/settlements":
		var input backoffice.FinanceSettlementInput
		if !decodeFinanceSettlementBody(w, r, &input) {
			return
		}
		input.EnforceEligibility = r.URL.Path == "/backoffice/finance/settlements"
		document, e := h.service.CreateFinanceSettlement(r.Context(), session.User, input)
		if e != nil {
			financeSettlementError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, document)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/settlements/"+r.PathValue("id")+"/approve":
		var input backoffice.FinanceSettlementApprovalInput
		if !decodeFinanceSettlementBody(w, r, &input) {
			return
		}
		input.ID = r.PathValue("id")
		document, e := h.service.ApproveFinanceSettlement(r.Context(), session.User, input)
		if e != nil {
			financeSettlementError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, document)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/settlements/"+r.PathValue("id")+"/payments":
		var input backoffice.FinanceSettlementPaymentInput
		if !decodeFinanceSettlementBody(w, r, &input) {
			return
		}
		input.SettlementID = r.PathValue("id")
		payment, document, e := h.service.RecordFinanceSettlementPayment(r.Context(), session.User, input)
		if e != nil {
			financeSettlementError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"payment": payment, "document": document})
	default:
		writeError(w, http.StatusNotFound, "not_found")
	}
}

func decodeFinanceSettlementBody(w http.ResponseWriter, r *http.Request, out any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func financeSettlementError(w http.ResponseWriter, err error) {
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
