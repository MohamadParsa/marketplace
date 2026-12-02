package httptransport

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (h *BannerHandler) ConfigureHomeWarmup(origin string, local bool) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if u.Scheme != "https" && !(local && u.Scheme == "http" && (host == "localhost" || (ip != nil && ip.IsLoopback()))) {
		return
	}
	u.Path = "/storefront/home"
	h.homeWarmURL = u.String()
}

func (h *BannerHandler) RefreshHomeCache(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	revision, err := h.service.InvalidateHomeCache(r.Context(), actor, r.Header.Get("Idempotency-Key"))
	if err != nil {
		commerceError(w, err)
		return
	}
	status := "pending"
	if h.homeWarmURL != "" {
		status = "unavailable"
		client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, h.homeWarmURL, nil)
		if err == nil {
			req.Header.Set("Cache-Control", "no-cache")
			res, err := client.Do(req)
			if err == nil {
				_, readErr := io.Copy(io.Discard, io.LimitReader(res.Body, 4<<20))
				res.Body.Close()
				if res.StatusCode == http.StatusOK && readErr == nil && strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
					status = "rebuilt"
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Revision int64  `json:"revision"`
		Warm     string `json:"warm"`
	}{revision, status})
}
