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
	case r.Method == http.MethodGet && financeRequestPath(r) == "/finance/settlement-payments/"+r.PathValue("id")+"/receipt":
		data, err := h.service.ReadFinancePayoutReceipt(r.Context(), session.User, r.PathValue("id"))
		if err != nil {
			financeSettlementError(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Disposition", "attachment; filename=payout-receipt.png")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(data)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/manual-payouts":
		h.manualPayout(w, r, session.User)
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
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/settlements/"+r.PathValue("id")+"/edit":
		var input backoffice.FinanceSettlementDraftChange
		if !decodeFinanceSettlementBody(w, r, &input) {
			return
		}
		result, e := h.service.EditFinanceSettlementDraft(r.Context(), session.User, r.PathValue("id"), input)
		if e != nil {
			financeSettlementError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, result)
	case r.Method == http.MethodPost && financeRequestPath(r) == "/finance/settlements/"+r.PathValue("id")+"/cancel":
		var input backoffice.FinanceDraftCancel
		if !decodeFinanceSettlementBody(w, r, &input) {
			return
		}
		result, e := h.service.CancelFinanceSettlementDraft(r.Context(), session.User, r.PathValue("id"), input)
		if e != nil {
			financeSettlementError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, result)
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

func (h *FinanceSettlementsHandler) manualPayout(w http.ResponseWriter, r *http.Request, user identity.User) {
	const maxReceipt = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxReceipt+128*1024)
	if err := r.ParseMultipartForm(maxReceipt + 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	defer r.MultipartForm.RemoveAll()
	var body struct {
		Settlement backoffice.FinanceSettlementInput `json:"settlement"`
		Payment    backoffice.FinanceManualPayout    `json:"payment"`
	}
	if err := json.Unmarshal([]byte(r.FormValue("input")), &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	file, _, err := r.FormFile("receipt")
	if err == nil {
		defer file.Close()
		body.Payment.Receipt, err = io.ReadAll(io.LimitReader(file, maxReceipt+1))
		if err != nil || len(body.Payment.Receipt) == 0 || len(body.Payment.Receipt) > maxReceipt {
			writeError(w, http.StatusBadRequest, "invalid_payout_receipt")
			return
		}
	} else if !errors.Is(err, http.ErrMissingFile) {
		writeError(w, http.StatusBadRequest, "invalid_payout_receipt")
		return
	}
	body.Settlement.Manual = &body.Payment
	document, err := h.service.CreateFinanceSettlement(r.Context(), user, body.Settlement)
	if err != nil {
		financeSettlementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, document)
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
