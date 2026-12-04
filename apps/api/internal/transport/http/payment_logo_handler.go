package httptransport

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) PaymentLogo(w http.ResponseWriter, r *http.Request) {
	data, err := h.service.ReadPaymentLogo(r.Context(), r.PathValue("id"))
	if err != nil {
		iconError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeContent(w, r, "logo.png", time.Time{}, bytes.NewReader(data))
}

func (h *CommerceHandler) UploadPaymentLogo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := h.actor(w, r, identity.SurfaceBackoffice)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, backoffice.MaxPaymentLogoBytes))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			iconError(w, backoffice.ErrIconTooLarge)
		} else {
			iconError(w, backoffice.ErrInvalidIcon)
		}
		return
	}
	id, err := h.service.UploadPaymentLogo(r.Context(), a, data)
	if err != nil {
		iconError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"logo_id": id, "logo_url": "/payment-logos/" + id})
}
