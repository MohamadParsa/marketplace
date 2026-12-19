package bootstrap_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestFinanceSurfaceAuthenticatesOnlyFinanceAccess(t *testing.T) {
	handler := bootstrap.NewHTTPHandler(config.Config{Environment: "test"})
	finance := loginAt(t, handler, "finance", "09000000004")
	financeToken := finance["token"].(string)

	request := httptest.NewRequest(http.MethodGet, "/finance/workspace", nil)
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance workspace: %d (%s)", response.Code, response.Body.String())
	}
	var workspace struct {
		Transfers []any `json:"transfers"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &workspace); err != nil {
		t.Fatal(err)
	}
	if len(workspace.Transfers) == 0 {
		t.Fatal("finance workspace did not expose financial data")
	}

	request = httptest.NewRequest(http.MethodPost, "/finance/commands", bytes.NewBufferString(`{
        "action":"transfer.resolve",
        "target":"TX-302",
        "version":1,
        "value":"success",
        "reason":"test",
        "idempotency_key":"finance-surface-test"
    }`))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("finance command: %d (%s)", response.Code, response.Body.String())
	}

	operationBody := `{"schema_version":1,"event_id":"finance-event-1","event_type":"order.placed","source":"cherriva","source_version":1,"order_id":"ORD-1043","item_id":"i2","store_id":"s2","currency":"IRR","amount":8400000,"quantity":2}`
	request = httptest.NewRequest(http.MethodPost, "/finance/operations", bytes.NewBufferString(operationBody))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("finance operation: %d (%s)", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/finance/operations", bytes.NewBufferString(operationBody))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance operation replay: %d (%s)", response.Code, response.Body.String())
	}

	createAccount := func(body string) string {
		request := httptest.NewRequest(http.MethodPost, "/finance/books/accounts", bytes.NewBufferString(body))
		request.Header.Set("Authorization", "Bearer "+financeToken)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusCreated {
			t.Fatalf("finance account: %d (%s)", response.Code, response.Body.String())
		}
		var value struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil || value.ID == "" {
			t.Fatalf("finance account response: %s", response.Body.String())
		}
		return value.ID
	}
	bankID := createAccount(`{"name":"بانک دفتر آزمون","kind":"bank","currency":"IRR"}`)
	cashID := createAccount(`{"name":"صندوق دفتر آزمون","kind":"cash","currency":"IRR"}`)
	entryBody := `{"entry_type":"ثبت آزمون","amount":1000,"currency":"IRR","from_account_id":"` + bankID + `","to_account_id":"` + cashID + `","idempotency_key":"book-http-1"}`
	request = httptest.NewRequest(http.MethodPost, "/finance/books/entries", bytes.NewBufferString(entryBody))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("finance book entry: %d (%s)", response.Code, response.Body.String())
	}
	var entry struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &entry); err != nil || entry.ID == "" {
		t.Fatalf("finance entry response: %s", response.Body.String())
	}
	postBody := `{"version":` + fmt.Sprint(entry.Version) + `,"idempotency_key":"book-http-post"}`
	request = httptest.NewRequest(http.MethodPost, "/finance/books/entries/"+entry.ID+"/post", bytes.NewBufferString(postBody))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance book post: %d (%s)", response.Code, response.Body.String())
	}
	contractBody := `{"gateway_id":"http-gateway","sub_gateway_id":"http-plan","name":"درگاه آزمون","currency":"IRR","gateway_fee_bps":100,"valid_from":"2026-12-01T00:00:00Z","idempotency_key":"http-contract-1"}`
	request = httptest.NewRequest(http.MethodPost, "/finance/gateway-contracts", bytes.NewBufferString(contractBody))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("finance gateway contract: %d (%s)", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/finance/receivables", nil)
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance receivables: %d (%s)", response.Code, response.Body.String())
	}
	statementBody := `{"source_type":"bank","account_id":"` + bankID + `","file_name":"statement-test.csv","file_hash":"statement-hash-1","currency":"IRR","rows":[{"external_id":"line-1","effective_at":"2026-12-18T08:00:00Z","amount":1000,"currency":"IRR","reference":"BANK-ROW-1","direction":"in"},{"external_id":"line-2","effective_at":"2026-12-18T08:00:00Z","amount":0,"currency":"IRR","reference":"BANK-ROW-2","direction":"in"}]}`
	request = httptest.NewRequest(http.MethodPost, "/finance/statements/preview", bytes.NewBufferString(statementBody))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance statement preview: %d (%s)", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/finance/statements/import", bytes.NewBufferString(statementBody))
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("finance statement import: %d (%s)", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/finance/statements", nil)
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance statements: %d (%s)", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/finance/reconciliation", nil)
	request.Header.Set("Authorization", "Bearer "+financeToken)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance reconciliation: %d (%s)", response.Code, response.Body.String())
	}

	viewer := loginAt(t, handler, "backoffice", "09000000005")["token"].(string)
	request = httptest.NewRequest(http.MethodGet, "/finance/workspace", nil)
	request.Header.Set("Authorization", "Bearer "+viewer)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("backoffice viewer token accepted on finance surface: %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/finance/auth/request-otp", bytes.NewBufferString(`{"phone":"09000000005"}`))
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("viewer was allowed to request finance OTP: %d", response.Code)
	}

	seed := backofficememory.Fixture()
	seed.Users = append(seed.Users, backoffice.User{
		ID: "finance-viewer", Phone: "09000000006", Name: "مشاهده‌گر مالی آزمون", Active: true,
	})
	seed.Access.Roles = append(seed.Access.Roles, identity.RoleDefinition{
		ID: "finance-viewer-role", Name: "مشاهده مالی آزمون", Scope: identity.ScopeGlobal,
		Permissions: []string{backoffice.FinanceRead}, Version: 1,
	})
	seed.Access.Grants = append(seed.Access.Grants, identity.RoleGrant{UserID: "finance-viewer", RoleID: "finance-viewer-role"})
	customHandler := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "test"}, backofficememory.New(seed))
	customViewer := loginAt(t, customHandler, "finance", "09000000006")["token"].(string)
	request = httptest.NewRequest(http.MethodGet, "/finance/workspace", nil)
	request.Header.Set("Authorization", "Bearer "+customViewer)
	response = httptest.NewRecorder()
	customHandler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("finance read role: %d (%s)", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/finance/commands", bytes.NewBufferString(`{
        "action":"transfer.resolve",
        "target":"TX-302",
        "version":1,
        "value":"success",
        "reason":"test",
        "idempotency_key":"finance-read-only"
    }`))
	request.Header.Set("Authorization", "Bearer "+customViewer)
	response = httptest.NewRecorder()
	customHandler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("finance read role was allowed to approve: %d", response.Code)
	}
}
