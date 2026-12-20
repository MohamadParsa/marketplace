package httptransport

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type ProductReviewsHandler struct {
	service     *backoffice.Service
	auth        *auth.Service
	mu          sync.Mutex
	submissions map[string]reviewLimit
	lastCleanup time.Time
}

type reviewLimit struct {
	At    time.Time
	Count int
}

func NewProductReviewsHandler(service *backoffice.Service, authService *auth.Service) *ProductReviewsHandler {
	return &ProductReviewsHandler{service: service, auth: authService, submissions: make(map[string]reviewLimit)}
}

func (h *ProductReviewsHandler) Public(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		page, err := h.service.PublicProductReviews(r.Context(), r.PathValue("id"), r.URL.Query().Get("cursor"))
		if err != nil {
			reviewError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPatch {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	var input backoffice.ProductReviewInput
	if !decodeReviewRequest(w, r, &input) {
		return
	}
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), identity.SurfaceCustomer)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	if !h.allowSubmission(r, session.User.ID, r.PathValue("id")) {
		writeError(w, http.StatusTooManyRequests, "review_rate_limited")
		return
	}
	var submitErr error
	if r.Method == http.MethodPatch {
		submitErr = h.service.EditProductReview(r.Context(), session.User, r.PathValue("id"), r.PathValue("review"), input)
	} else {
		submitErr = h.service.SubmitProductReview(r.Context(), session.User, r.PathValue("id"), input)
	}
	if submitErr != nil {
		reviewError(w, submitErr)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ProductReviewsHandler) Admin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), identity.SurfaceBackoffice)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	if session.User.Role != identity.RoleSuperAdmin {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if r.Method == http.MethodGet {
		status := r.URL.Query().Get("status")
		if status == "" {
			status = "pending"
		}
		page, err := h.service.AdminProductReviews(r.Context(), session.User, status, r.URL.Query().Get("cursor"), backoffice.ProductModerationFilter{Search: r.URL.Query().Get("q"), Category: r.URL.Query().Get("category")})
		if err != nil {
			reviewError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, page)
		return
	}
	var decision backoffice.ProductReviewDecision
	if !decodeReviewRequest(w, r, &decision) {
		return
	}
	if err := h.service.DecideProductReview(r.Context(), session.User, r.PathValue("id"), decision); err != nil {
		reviewError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeReviewRequest(w http.ResponseWriter, r *http.Request, input any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "json_required")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(input) != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func reviewError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, backoffice.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request")
	case errors.Is(err, backoffice.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, backoffice.ErrReviewSubmissionsClosed):
		writeError(w, http.StatusForbidden, "review_submissions_closed")
	case errors.Is(err, backoffice.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, backoffice.ErrConflict):
		writeError(w, http.StatusConflict, "review_conflict")
	default:
		writeError(w, http.StatusServiceUnavailable, "reviews_unavailable")
	}
}

func (h *ProductReviewsHandler) allowSubmission(r *http.Request, userID, productID string) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if now.Sub(h.lastCleanup) >= time.Minute {
		for source, window := range h.submissions {
			if now.Sub(window.At) >= time.Hour {
				delete(h.submissions, source)
			}
		}
		h.lastCleanup = now
	}
	limits := []struct {
		key    string
		max    int
		window time.Duration
	}{{"ip:" + host, 20, 10 * time.Minute}, {"user:" + userID, 5, 10 * time.Minute}, {"product:" + productID, 100, time.Hour}}
	for _, limit := range limits {
		state := h.submissions[limit.key]
		if !state.At.IsZero() && now.Sub(state.At) < limit.window && state.Count >= limit.max {
			return false
		}
	}
	for _, limit := range limits {
		state := h.submissions[limit.key]
		if state.At.IsZero() || now.Sub(state.At) >= limit.window {
			state = reviewLimit{At: now}
		}
		state.Count++
		h.submissions[limit.key] = state
	}
	return true
}
