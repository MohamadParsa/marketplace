package httptransport

import (
	"errors"
	"net/http"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceReportsHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewFinanceReportsHandler(service *backoffice.Service, authService *auth.Service) *FinanceReportsHandler {
	return &FinanceReportsHandler{service: service, auth: authService}
}

func (h *FinanceReportsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	surface := identity.SurfaceFinance
	switch r.URL.Path {
	case "/backoffice/finance/reports", "/backoffice/finance/dashboard":
		surface = identity.SurfaceBackoffice
	case "/seller/finance/reports":
		surface = identity.SurfaceSeller
	}
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), surface)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	query, err := financeReportQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_report_filter")
		return
	}
	var view any
	if r.URL.Path == "/backoffice/finance/dashboard" {
		view, err = h.service.ReadFinanceDashboard(r.Context(), session.User, query.From, query.To)
	} else {
		view, err = h.service.ReadFinanceReport(r.Context(), session.User, query)
	}
	if err != nil {
		status, code := http.StatusInternalServerError, "internal_error"
		switch {
		case errors.Is(err, backoffice.ErrForbidden):
			status, code = http.StatusForbidden, "forbidden"
		case errors.Is(err, backoffice.ErrInvalid):
			status, code = http.StatusBadRequest, "invalid_request"
		}
		writeError(w, status, code)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func financeReportQuery(r *http.Request) (backoffice.FinanceReportQuery, error) {
	values := r.URL.Query()
	query := backoffice.FinanceReportQuery{SettlementOverview: values.Get("settlement_overview") == "true", OrderID: values.Get("order_id"), Reference: values.Get("reference"), Kind: values.Get("kind"), StoreID: values.Get("store_id"), CategoryID: values.Get("category_id"), GatewayID: values.Get("gateway_id"), SubGatewayID: values.Get("sub_gateway_id"), Status: values.Get("status"), Currency: values.Get("currency")}
	for key, target := range map[string]**time.Time{"from": &query.From, "to": &query.To} {
		value := values.Get(key)
		if value == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return backoffice.FinanceReportQuery{}, err
		}
		*target = &parsed
	}
	if query.From != nil && query.To != nil && !query.From.Before(*query.To) {
		return backoffice.FinanceReportQuery{}, backoffice.ErrInvalid
	}
	return query, nil
}
