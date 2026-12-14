package httptransport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type VitrineHandler struct {
	service            *backoffice.Service
	auth               *auth.Service
	localStorefrontURL string
}

func NewVitrineHandler(service *backoffice.Service, auth *auth.Service, storefrontBase string) *VitrineHandler {
	h := &VitrineHandler{service: service, auth: auth}
	if u, err := url.Parse(storefrontBase); err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		(u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") {
		h.localStorefrontURL = (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
	}
	return h
}

func (h *VitrineHandler) Register(mux *http.ServeMux, staff bool) {
	mux.HandleFunc("GET /vitrine-media/{asset}", func(w http.ResponseWriter, r *http.Request) {
		asset, err := h.service.ReadVitrineImage(r.Context(), nil, "", r.PathValue("asset"))
		writeVitrineMedia(w, asset, err)
	})
	if !staff {
		return
	}
	for _, surface := range []identity.Surface{identity.SurfaceBackoffice, identity.SurfaceSeller} {
		base := "/" + string(surface) + "/vitrines"
		mux.HandleFunc("GET "+base, h.staff(surface, h.list))
		mux.HandleFunc("PATCH "+base+"/{id}/brand", h.staff(surface, h.brand))
		mux.HandleFunc("GET "+base+"/{id}/sections", h.staff(surface, h.sections))
		mux.HandleFunc("POST "+base+"/{id}/sections", h.staff(surface, h.sections))
		mux.HandleFunc("POST "+base+"/{id}/sections/copy", h.staff(surface, h.copySection))
		mux.HandleFunc("POST "+base+"/{id}/sections/presets", h.staff(surface, h.addPresets))
		mux.HandleFunc("GET "+base+"/{id}/preview", h.staff(surface, h.preview))
		mux.HandleFunc("POST "+base+"/{id}/logo", h.staff(surface, h.upload))
		mux.HandleFunc("POST "+base+"/{id}/sections/{section}/media/{slot}", h.staff(surface, h.upload))
		mux.HandleFunc("GET "+base+"/{id}/assets/{asset}", h.staff(surface, h.asset))
	}
	mux.HandleFunc("POST /backoffice/vitrines", h.staff(identity.SurfaceBackoffice, h.save))
	mux.HandleFunc("PUT /backoffice/vitrines/{id}", h.staff(identity.SurfaceBackoffice, h.save))
	mux.HandleFunc("POST /backoffice/vitrines/{id}/verify-domain", h.staff(identity.SurfaceBackoffice, h.verify))
}

type vitrineStaffAction func(http.ResponseWriter, *http.Request, identity.User)

func (h *VitrineHandler) staff(surface identity.Surface, next vitrineStaffAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		session, err := h.auth.Authenticate(r.Context(), bearer(r.Header.Get("Authorization")), surface)
		if err != nil {
			writeSessionError(w, err)
			return
		}
		next(w, r, session.User)
	}
}

func (h *VitrineHandler) list(w http.ResponseWriter, r *http.Request, actor identity.User) {
	out, err := h.service.VitrineDirectory(r.Context(), actor)
	commerceResult(w, r, struct {
		backoffice.VitrineDirectory
		LocalStorefrontURL string `json:"local_storefront_url,omitempty"`
	}{out, h.localStorefrontURL}, err)
}

func (h *VitrineHandler) save(w http.ResponseWriter, r *http.Request, actor identity.User) {
	var in backoffice.VitrineSettingsInput
	if !commerceBody(w, r, &in) {
		return
	}
	out, err := h.service.SaveVitrineSettings(r.Context(), actor, r.PathValue("id"), in)
	if errors.Is(err, backoffice.ErrVitrineDomainTaken) {
		writeError(w, http.StatusConflict, "vitrine_domain_taken")
		return
	}
	commerceResult(w, r, out, err)
}

func (h *VitrineHandler) brand(w http.ResponseWriter, r *http.Request, actor identity.User) {
	var in backoffice.VitrineBrandInput
	if !commerceBody(w, r, &in) {
		return
	}
	out, err := h.service.SaveVitrineBrand(r.Context(), actor, r.PathValue("id"), in)
	commerceResult(w, r, out, err)
}

func (h *VitrineHandler) verify(w http.ResponseWriter, r *http.Request, actor identity.User) {
	var in struct {
		Version int `json:"version"`
	}
	if !commerceBody(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	out, err := h.service.VerifyVitrineDomain(ctx, actor, r.PathValue("id"), in.Version)
	if errors.Is(err, backoffice.ErrVitrineDNS) {
		writeError(w, 422, "vitrine_dns_unverified")
		return
	}
	commerceResult(w, r, out, err)
}

func (h *VitrineHandler) sections(w http.ResponseWriter, r *http.Request, actor identity.User) {
	if r.Method == http.MethodGet {
		out, err := h.service.VitrineSections(r.Context(), actor, r.PathValue("id"))
		commerceResult(w, r, out, err)
		return
	}
	var cmd backoffice.Command
	if !commerceBody(w, r, &cmd) {
		return
	}
	if err := h.service.ChangeVitrineSection(r.Context(), actor, r.PathValue("id"), cmd); err != nil {
		commerceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *VitrineHandler) addPresets(w http.ResponseWriter, r *http.Request, actor identity.User) {
	var in struct {
		Theme string `json:"theme"`
	}
	if !commerceBody(w, r, &in) {
		return
	}
	out, err := h.service.AddVitrineBannerPresets(r.Context(), actor, r.PathValue("id"), in.Theme)
	commerceResult(w, r, out, err)
}

func (h *VitrineHandler) copySection(w http.ResponseWriter, r *http.Request, actor identity.User) {
	var in struct {
		Source string `json:"source_id"`
	}
	if !commerceBody(w, r, &in) {
		return
	}
	out, err := h.service.CopyMainVitrineSection(r.Context(), actor, r.PathValue("id"), in.Source)
	commerceResult(w, r, out, err)
}

func (h *VitrineHandler) preview(w http.ResponseWriter, r *http.Request, actor identity.User) {
	out, err := h.service.PreviewVitrine(r.Context(), actor, r.PathValue("id"))
	commerceResult(w, r, out, err)
}

func (h *VitrineHandler) asset(w http.ResponseWriter, r *http.Request, actor identity.User) {
	data, err := h.service.ReadVitrineImage(r.Context(), &actor, r.PathValue("id"), r.PathValue("asset"))
	writeVitrineMedia(w, data, err)
}

func (h *VitrineHandler) upload(w http.ResponseWriter, r *http.Request, actor identity.User) {
	r.Body = http.MaxBytesReader(w, r.Body, backoffice.MaxBannerBytes+16384)
	reader, err := r.MultipartReader()
	if err != nil {
		commerceError(w, backoffice.ErrInvalid)
		return
	}
	var raw []byte
	version := 0
	for {
		part, partErr := reader.NextPart()
		if partErr == io.EOF {
			break
		}
		if partErr != nil {
			commerceError(w, backoffice.ErrInvalid)
			return
		}
		switch part.FormName() {
		case "file":
			if raw != nil || part.FileName() == "" {
				commerceError(w, backoffice.ErrInvalid)
				return
			}
			raw, err = io.ReadAll(io.LimitReader(part, backoffice.MaxBannerBytes+1))
			if err != nil || len(raw) > backoffice.MaxBannerBytes {
				writeError(w, 413, "image_too_large")
				return
			}
		case "version":
			if version != 0 {
				commerceError(w, backoffice.ErrInvalid)
				return
			}
			b, e := io.ReadAll(io.LimitReader(part, 16))
			version, err = strconv.Atoi(strings.TrimSpace(string(b)))
			if e != nil || err != nil || version < 1 {
				commerceError(w, backoffice.ErrInvalid)
				return
			}
		default:
			commerceError(w, backoffice.ErrInvalid)
			return
		}
	}
	if version < 1 || len(raw) == 0 {
		commerceError(w, backoffice.ErrInvalid)
		return
	}
	slot := r.PathValue("slot")
	if slot == "" {
		slot = "logo"
	}
	out, err := h.service.SaveVitrineImage(r.Context(), actor, r.PathValue("id"), r.PathValue("section"), slot, version, raw)
	commerceResult(w, r, out, err)
}

func writeVitrineMedia(w http.ResponseWriter, asset content.BannerAsset, err error) {
	if err != nil {
		iconError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(asset.Data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(asset.Data)
}
