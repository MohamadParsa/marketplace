package httptransport

import (
	"bytes"
	"encoding/json"
	"net/http"
	"regexp"
)

var escapedProductQuerySeparator = regexp.MustCompile(`(?:\\|%5[cC])u0026((?:utm_source|utm_medium|utm_campaign|utm_id|utm_term|utm_content|variant|offer|group)=)`)

func normalizeProductFeedQuery(query string) string {
	// Raw JSON copied into a browser may retain the JSON representation of '&'.
	return escapedProductQuerySeparator.ReplaceAllString(query, "&$1")
}

func writeMarketplaceFeedJSON(w http.ResponseWriter, r *http.Request, data any) {
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	// Feeds are delivered as JSON. Keep URLs usable when copied from the raw response.
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(data); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error")
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		writeCatalogJSONBody(w, r, body.Bytes())
		return
	}
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(body.Bytes())
}
