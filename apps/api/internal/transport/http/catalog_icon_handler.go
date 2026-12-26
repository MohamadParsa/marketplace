package httptransport

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type CatalogIconHandler struct {
	service    *backoffice.Service
	auth       *auth.Service
	thumbnails thumbnailCache
}

func NewCatalogIconHandler(service *backoffice.Service, authService *auth.Service) *CatalogIconHandler {
	return &CatalogIconHandler{service: service, auth: authService, thumbnails: newThumbnailCache()}
}

func (h *CatalogIconHandler) Read(w http.ResponseWriter, r *http.Request) {
	data, err := h.service.ReadCatalogIcon(r.Context(), r.PathValue("id"))
	if err != nil {
		iconError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, no-cache")
	tag := fmt.Sprintf("\"%x\"", sha256.Sum256(data))
	size, _ := strconv.Atoi(r.URL.Query().Get("thumb"))
	thumbnail := size == 240 || size == 480
	if thumbnail {
		tag = strings.TrimSuffix(tag, "\"") + "-card" + strconv.Itoa(size) + "-v1\""
	}
	w.Header().Set("ETag", tag)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if thumbnail {
		data = h.thumbnails.get(tag, data, size)
		w.Header().Set("Content-Type", http.DetectContentType(data))
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *CatalogIconHandler) Upload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	surface := identity.SurfaceBackoffice
	if strings.HasPrefix(r.URL.Path, "/seller/") {
		surface = identity.SurfaceSeller
	}
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), surface)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	if surface != identity.SurfaceSeller && session.User.Role != identity.RoleSuperAdmin && session.User.Role != identity.RoleOperations && !slices.Contains(session.User.Permissions, iconUploadPermission(r.PathValue("kind"))) {
		iconError(w, backoffice.ErrForbidden)
		return
	}
	maxBytes := int64(backoffice.MaxIconBytes)
	if r.PathValue("kind") == "product" || r.PathValue("kind") == "product-gallery" {
		maxBytes = backoffice.MaxProductImageBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+16*1024)
	if err := r.ParseMultipartForm(maxBytes + 16*1024); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			iconError(w, backoffice.ErrIconTooLarge)
		} else {
			iconError(w, backoffice.ErrInvalid)
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	for key, fields := range r.MultipartForm.Value {
		if (key != "version" && key != "idempotency_key") || len(fields) != 1 {
			iconError(w, backoffice.ErrInvalid)
			return
		}
	}
	if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["file"]) != 1 {
		iconError(w, backoffice.ErrInvalid)
		return
	}
	version, err := strconv.Atoi(r.FormValue("version"))
	if err != nil {
		iconError(w, backoffice.ErrInvalid)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		iconError(w, backoffice.ErrInvalid)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		iconError(w, backoffice.ErrInvalid)
		return
	}
	err = h.service.SetCatalogIcon(r.Context(), session.User, r.PathValue("kind"), r.PathValue("target"), version, r.FormValue("idempotency_key"), data)
	if err != nil {
		iconError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func iconError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "internal_error"
	switch {
	case errors.Is(err, backoffice.ErrForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.Is(err, backoffice.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, backoffice.ErrConflict):
		status, code = http.StatusConflict, "version_conflict"
	case errors.Is(err, backoffice.ErrIconTooLarge):
		status, code = http.StatusRequestEntityTooLarge, "icon_too_large"
	case errors.Is(err, backoffice.ErrInvalidIcon):
		status, code = http.StatusBadRequest, "invalid_icon"
	case errors.Is(err, backoffice.ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_request"
	}
	writeError(w, status, code)
}

func (h *CatalogIconHandler) Preview(w http.ResponseWriter, r *http.Request) {
	surface := identity.SurfaceBackoffice
	if strings.HasPrefix(r.URL.Path, "/seller/") {
		surface = identity.SurfaceSeller
	}
	session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), surface)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	data, err := h.service.ReadManagedIcon(r.Context(), session.User, r.PathValue("id"))
	if err != nil {
		iconError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func iconUploadPermission(kind string) string {
	if kind == "product-gallery" {
		return "product.icon.set"
	}
	return kind + ".icon.set"
}
