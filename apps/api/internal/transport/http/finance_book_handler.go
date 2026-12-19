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

type FinanceBookHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceBookHandler(service *backoffice.Service, authService *auth.Service) *FinanceBookHandler {
	return &FinanceBookHandler{service: service, auth: authService}
}

func (h *FinanceBookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), identity.SurfaceFinance)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/finance/books":
		view, e := h.service.ReadFinanceBook(r.Context(), session.User)
		if e != nil {
			financeBookError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/books/accounts":
		var input backoffice.FinanceAccountInput
		if !decodeFinanceBookBody(w, r, &input) {
			return
		}
		account, e := h.service.CreateFinanceAccount(r.Context(), session.User, input)
		if e != nil {
			financeBookError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, account)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/books/entries":
		var input backoffice.FinanceBookEntryInput
		if !decodeFinanceBookBody(w, r, &input) {
			return
		}
		entry, e := h.service.CreateFinanceBookEntry(r.Context(), session.User, input)
		if e != nil {
			financeBookError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/books/entries/"+r.PathValue("id")+"/post":
		var input backoffice.FinanceBookMutationInput
		if !decodeFinanceBookBody(w, r, &input) {
			return
		}
		input.ID = r.PathValue("id")
		entry, e := h.service.PostFinanceBookEntry(r.Context(), session.User, input)
		if e != nil {
			financeBookError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, entry)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/books/entries/"+r.PathValue("id")+"/reverse":
		var input backoffice.FinanceBookMutationInput
		if !decodeFinanceBookBody(w, r, &input) {
			return
		}
		input.ID = r.PathValue("id")
		entry, e := h.service.ReverseFinanceBookEntry(r.Context(), session.User, input)
		if e != nil {
			financeBookError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	case r.Method == http.MethodPost && r.URL.Path == "/finance/books/entries/"+r.PathValue("id")+"/adjust":
		var input backoffice.FinanceBookMutationInput
		if !decodeFinanceBookBody(w, r, &input) {
			return
		}
		input.ID = r.PathValue("id")
		entry, e := h.service.AdjustFinanceBookEntry(r.Context(), session.User, input)
		if e != nil {
			financeBookError(w, e)
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	default:
		writeError(w, http.StatusNotFound, "not_found")
	}
}

func decodeFinanceBookBody(w http.ResponseWriter, r *http.Request, out any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func financeBookError(w http.ResponseWriter, err error) {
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
