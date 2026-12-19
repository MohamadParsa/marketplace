package httptransport

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceStatementsHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceStatementsHandler(service *backoffice.Service, authService *auth.Service) *FinanceStatementsHandler {
	return &FinanceStatementsHandler{service: service, auth: authService}
}

func (h *FinanceStatementsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), identity.SurfaceFinance)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/finance/statements" {
		view, e := h.service.ReadFinanceStatements(r.Context(), session.User)
		if e != nil {
			financeStatementError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, view)
		return
	}
	if r.Method != http.MethodPost || (r.URL.Path != "/finance/statements/preview" && r.URL.Path != "/finance/statements/import") {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	input, e := decodeFinanceStatementInput(r)
	if e != nil {
		writeError(w, http.StatusBadRequest, "invalid_statement_input")
		return
	}
	if r.URL.Path == "/finance/statements/preview" {
		preview, e := h.service.PreviewFinanceStatement(r.Context(), session.User, input)
		if e != nil {
			financeStatementError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}
	result, e := h.service.ImportFinanceStatement(r.Context(), session.User, input)
	if e != nil {
		financeStatementError(w, e)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func decodeFinanceStatementInput(r *http.Request) (backoffice.FinanceStatementInput, error) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil && media == "multipart/form-data" {
		return decodeStatementMultipart(r)
	}
	var input backoffice.FinanceStatementInput
	decoder := json.NewDecoder(io.LimitReader(r.Body, 8*1024*1024+1))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return input, errors.New("invalid_json")
	}
	return input, nil
}

func decodeStatementMultipart(r *http.Request) (backoffice.FinanceStatementInput, error) {
	if err := r.ParseMultipartForm(8 * 1024 * 1024); err != nil {
		return backoffice.FinanceStatementInput{}, err
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return backoffice.FinanceStatementInput{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8*1024*1024+1))
	if err != nil || len(data) > 8*1024*1024 {
		return backoffice.FinanceStatementInput{}, errors.New("file_too_large")
	}
	rows, err := parseStatementCSV(data, r.FormValue("currency"))
	if err != nil {
		return backoffice.FinanceStatementInput{}, err
	}
	sum := sha256.Sum256(data)
	computedHash := hex.EncodeToString(sum[:])
	fileHash := r.FormValue("file_hash")
	if fileHash != "" && fileHash != computedHash {
		return backoffice.FinanceStatementInput{}, errors.New("file_hash_mismatch")
	}
	fileHash = computedHash
	return backoffice.FinanceStatementInput{SourceType: r.FormValue("source_type"), AccountID: r.FormValue("account_id"), ProviderID: r.FormValue("provider_id"), FileName: header.Filename, FileHash: fileHash, Currency: r.FormValue("currency"), Rows: rows}, nil
}

func parseStatementCSV(data []byte, currency string) ([]backoffice.FinanceStatementRowInput, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	header, err := reader.Read()
	if err != nil {
		return nil, err
	}
	columns := map[string]int{}
	for i, name := range header {
		columns[strings.TrimSpace(strings.ToLower(name))] = i
	}
	for _, required := range []string{"date", "amount", "reference", "direction"} {
		if _, ok := columns[required]; !ok {
			return nil, errors.New("missing_csv_column")
		}
	}
	rows := []backoffice.FinanceStatementRowInput{}
	for {
		record, e := reader.Read()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return nil, e
		}
		value := func(name string) string {
			if index, ok := columns[name]; ok && index < len(record) {
				return strings.TrimSpace(record[index])
			}
			return ""
		}
		amount, _ := strconv.ParseInt(value("amount"), 10, 64)
		date, _ := time.Parse(time.RFC3339, value("date"))
		rows = append(rows, backoffice.FinanceStatementRowInput{ExternalID: value("external_id"), EffectiveAt: date, Amount: amount, Currency: currency, Reference: value("reference"), Direction: value("direction"), ProviderBatchID: value("provider_batch_id"), GatewayID: value("gateway_id"), SubGatewayID: value("sub_gateway_id")})
	}
	return rows, nil
}

func financeStatementError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, backoffice.ErrForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.Is(err, backoffice.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_statement_input"
	case errors.Is(err, backoffice.ErrConflict):
		status, code = http.StatusConflict, "statement_conflict"
	}
	writeError(w, status, code)
}
