package httptransport

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type BackofficeHandler struct {
	service *backoffice.Service
	auth    *auth.Service
}

func NewBackofficeHandler(service *backoffice.Service, authService *auth.Service) *BackofficeHandler {
	return &BackofficeHandler{service: service, auth: authService}
}
func (h *BackofficeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := bearer(r.Header.Get("Authorization"))
	surface := identity.SurfaceBackoffice
	if strings.HasPrefix(r.URL.Path, "/seller/") {
		surface = identity.SurfaceSeller
	} else if strings.HasPrefix(r.URL.Path, "/finance/") {
		surface = identity.SurfaceFinance
	}
	session, err := h.auth.Authenticate(r.Context(), token, surface)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	if r.Method == http.MethodGet {
		if r.URL.Path == "/backoffice/catalog/product-seo/preview" {
			h.previewCategoryProductSEO(w, r, session.User)
			return
		}
		if r.URL.Path == "/backoffice/catalog/availability" {
			query := r.URL.Query()
			page := 1
			if raw := query.Get("page"); raw != "" {
				var parseErr error
				page, parseErr = strconv.Atoi(raw)
				if parseErr != nil {
					writeError(w, 400, "invalid_request")
					return
				}
			}
			report, err := h.service.ReadCatalogAvailability(r.Context(), session.User, query.Get("category"), query.Get("store"), page)
			switch {
			case errors.Is(err, backoffice.ErrForbidden):
				writeError(w, 403, "forbidden")
			case errors.Is(err, backoffice.ErrInvalid):
				writeError(w, 400, "invalid_request")
			case err != nil:
				writeError(w, 503, "catalog_unavailable")
			default:
				writeJSON(w, http.StatusOK, report)
			}
			return
		}
		read := h.service.Read
		if surface == identity.SurfaceBackoffice {
			switch r.URL.Query().Get("view") {
			case "overview":
				read = h.service.ReadPanelOverview
			case "catalog-directory":
				read = h.service.ReadCatalogDirectory
			}
		} else if r.URL.Query().Get("view") == "overview" || r.URL.Query().Get("view") == "catalog-directory" {
			writeError(w, 403, "forbidden")
			return
		}
		state, err := read(r.Context(), session.User)
		if err != nil {
			if errors.Is(err, backoffice.ErrForbidden) {
				writeError(w, 403, "forbidden")
				return
			}
			writeError(w, 500, "internal_error")
			return
		}
		if r.URL.Query().Get("user_directory") == "separate" {
			state.Users = nil
		}
		writeWorkspace(w, r, panelWorkspace(state))
		return
	}
	var input struct {
		backoffice.Command
		Reauthentication *struct {
			RequestID string `json:"request_id"`
			Code      string `json:"code"`
		} `json:"reauthentication"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, 400, "invalid_request")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, 400, "invalid_request")
		return
	}
	var confirm func() error
	if input.Reauthentication != nil {
		confirm = func() error {
			return h.auth.ConfirmAdminOTP(r.Context(), token, input.Reauthentication.RequestID, input.Reauthentication.Code)
		}
	}
	err = h.service.ExecuteWithReauthentication(r.Context(), session.User, input.Command, confirm)
	if err != nil {
		var gold *backoffice.GoldError
		if errors.As(err, &gold) {
			commerceError(w, err)
			return
		}
		status := 500
		code := "internal_error"
		switch {
		case errors.Is(err, backoffice.ErrForbidden),
			errors.Is(err, backoffice.ErrReauthenticationRequired),
			errors.Is(err, backoffice.ErrInvalidReauthentication):
			status = 403
		case errors.Is(err, backoffice.ErrInvalid), errors.Is(err, backoffice.ErrInvalidPurchaseCost):
			status = 400
		case errors.Is(err, backoffice.ErrConflict):
			status = 409
		case errors.Is(err, backoffice.ErrNotFound):
			status = 404
		}
		if status != 500 {
			code = strings.TrimSpace(err.Error())
		}
		writeError(w, status, code)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BackofficeHandler) previewCategoryProductSEO(w http.ResponseWriter, r *http.Request, user identity.User) {
	query := r.URL.Query()
	category := query.Get("category")
	version, versionErr := strconv.Atoi(query.Get("version"))
	overwrite, modeErr := strconv.ParseBool(query.Get("overwrite"))
	if category == "" || len(category) > 160 || version < 1 || versionErr != nil || modeErr != nil {
		writeError(w, 400, "invalid_request")
		return
	}
	preview, err := h.service.PreviewCategoryProductSEO(r.Context(), user, category, version, overwrite)
	switch {
	case errors.Is(err, backoffice.ErrForbidden):
		writeError(w, 403, "forbidden")
	case errors.Is(err, backoffice.ErrNotFound):
		writeError(w, 404, "not_found")
	case errors.Is(err, backoffice.ErrConflict):
		writeError(w, 409, "conflict")
	case err != nil:
		writeError(w, 500, "internal_error")
	default:
		writeJSON(w, http.StatusOK, preview)
	}
}

func writeWorkspace(w http.ResponseWriter, r *http.Request, state backoffice.Workspace) {
	w.Header().Add("Vary", "Accept-Encoding")
	if !acceptsWorkspaceGzip(r.Header) {
		writeJSON(w, http.StatusOK, state)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	compressed, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	defer compressed.Close()
	_ = json.NewEncoder(compressed).Encode(state)
}

func acceptsWorkspaceGzip(headers http.Header) bool {
	for _, value := range headers.Values("Accept-Encoding") {
		for _, coding := range strings.Split(value, ",") {
			name, params, hasParams := strings.Cut(coding, ";")
			if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
				continue
			}
			if !hasParams {
				return true
			}
			key, value, found := strings.Cut(strings.TrimSpace(params), "=")
			quality, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			return found && strings.EqualFold(strings.TrimSpace(key), "q") && err == nil && quality > 0 && quality <= 1
		}
	}
	return false
}
