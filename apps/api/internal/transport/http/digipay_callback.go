package httptransport

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func (h *CommerceHandler) DigipayCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && !r.URL.Query().Has("attempt") {
		h.DigipaySimulator(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	query := r.URL.Query()
	if len(query["attempt"]) != 1 || query.Get("attempt") == "" {
		http.Redirect(w, r, "/cart?payment=verification-error", http.StatusSeeOther)
		return
	}
	in := backoffice.DigipayLiveCallback{EmptyReturn: r.Method == http.MethodGet}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		content, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		fields := map[string]string{}
		names := []string{"result", "amount", "providerId", "trackingCode", "type"}
		if content == "application/json" {
			raw, e := io.ReadAll(r.Body)
			var object map[string]json.RawMessage
			if e == nil && json.Unmarshal(raw, &object) == nil {
				for _, name := range names {
					if value := object[name]; len(value) != 0 {
						var text string
						if json.Unmarshal(value, &text) == nil {
							fields[name] = text
						} else if name == "amount" || name == "type" {
							fields[name] = strings.TrimSpace(string(value))
						}
					}
				}
			}
		} else if r.ParseForm() == nil {
			for _, name := range names {
				if len(r.PostForm[name]) == 1 {
					fields[name] = r.PostForm.Get(name)
				}
			}
		}
		in = backoffice.DigipayLiveCallback{Result: fields["result"], Amount: fields["amount"], ProviderID: fields["providerId"], Tracking: fields["trackingCode"], Type: fields["type"]}
	}
	ret, e := h.service.RecordDigipayLiveCallback(r.Context(), query.Get("attempt"), r.Host, in)
	if ret.OrderNumber == "" {
		http.Redirect(w, r, "/cart?payment=verification-error", http.StatusSeeOther)
		return
	}
	result := ret.Outcome
	if result == "" {
		result = "returned"
	}
	if e != nil {
		result = "verification-error"
	}
	http.Redirect(w, r, "/account/orders/"+ret.OrderNumber+"?"+url.Values{"payment": {result}}.Encode(), http.StatusSeeOther)
}
