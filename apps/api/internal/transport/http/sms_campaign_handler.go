package httptransport

import (
	"context"
	"net/http"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func (h *CommerceHandler) SMSCampaignEntry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("Sec-GPC") == "1" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if (r.Host != "www.cherriva.ir" && r.Host != "cherriva.ir") ||
		r.Header.Get("Origin") != "https://"+r.Host {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("X-Robots-Tag", "noindex")
	r.Body = http.MaxBytesReader(w, r.Body, 512)
	var input backoffice.SMSCampaignVisit
	if !commerceBody(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 800*time.Millisecond)
	defer cancel()
	if err := h.service.RecordSMSCampaignVisit(ctx, input); err != nil {
		commerceResult(w, r, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
