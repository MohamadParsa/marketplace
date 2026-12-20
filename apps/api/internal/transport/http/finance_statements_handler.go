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
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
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
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), financeRequestSurface(r))
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method == http.MethodGet && financeRequestPath(r) == "/finance/statements" {
		view, e := h.service.ReadFinanceStatements(r.Context(), session.User)
		if e != nil {
			financeStatementError(w, e)
			return
		}
		writeJSON(w, http.StatusOK, view)
		return
	}
	if r.Method == http.MethodPost && financeRequestPath(r) == "/finance/statements/batches/"+r.PathValue("id")+"/cancel" {
		var input struct {
			Reason string `json:"reason"`
		}
		if !decodeFinanceBookBody(w, r, &input) {
			return
		}
		result, err := h.service.CancelFinanceStatementBatch(r.Context(), session.User, r.PathValue("id"), input.Reason)
		if err != nil {
			financeStatementError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	if r.Method != http.MethodPost || (financeRequestPath(r) != "/finance/statements/preview" && financeRequestPath(r) != "/finance/statements/import") {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, (8<<20)+(128<<10))
	input, e := decodeFinanceStatementInput(r)
	if e != nil {
		code := "invalid_statement_input"
		switch e.Error() {
		case "file_too_large", "missing_csv_column", "invalid_csv", "missing_file", "invalid_zibal_xlsx", "missing_zibal_column", "statement_row_limit":
			code = e.Error()
		}
		writeError(w, http.StatusBadRequest, code)
		return
	}
	if financeRequestPath(r) == "/finance/statements/preview" {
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
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		return backoffice.FinanceStatementInput{}, errors.New("missing_file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8*1024*1024+1))
	if err != nil || len(data) > 8*1024*1024 {
		return backoffice.FinanceStatementInput{}, errors.New("file_too_large")
	}
	source, currency := r.FormValue("source_type"), r.FormValue("currency")
	provider := r.FormValue("provider_id")
	var rows []backoffice.FinanceStatementRowInput
	var skipped int
	if source == finance.StatementProviderTransaction {
		rows, skipped, err = parseZibalStatementXLSX(data, provider)
	} else {
		rows, err = parseStatementCSV(data, currency)
	}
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
	return backoffice.FinanceStatementInput{SourceType: source, AccountID: r.FormValue("account_id"), ProviderID: provider, FileName: header.Filename, FileHash: fileHash, Currency: currency, Rows: rows, SkippedCount: skipped}, nil
}

func parseStatementCSV(data []byte, currency string) ([]backoffice.FinanceStatementRowInput, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	header, err := reader.Read()
	if err != nil {
		return nil, errors.New("invalid_csv")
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
	location, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return nil, err
	}
	rows := []backoffice.FinanceStatementRowInput{}
	for {
		record, e := reader.Read()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return nil, errors.New("invalid_csv")
		}
		value := func(name string) string {
			if index, ok := columns[name]; ok && index < len(record) {
				return strings.TrimSpace(record[index])
			}
			return ""
		}
		amount, _ := strconv.ParseInt(value("amount"), 10, 64)
		date, err := time.Parse(time.RFC3339, value("date"))
		if err != nil {
			date, _ = time.ParseInLocation(time.DateOnly, value("date"), location)
		}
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
