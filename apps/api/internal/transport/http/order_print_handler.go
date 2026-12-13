package httptransport

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

//go:embed order-print.html
var orderPrintHTML string

var persianPrintDigits = strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹", ".", "٫")
var orderPrintTemplate = template.Must(template.New("order-print").Funcs(template.FuncMap{
	"digits": persianPrintDigits.Replace,
	"qty":    func(n int) string { return persianPrintDigits.Replace(strconv.Itoa(n)) },
	"money": func(n commerce.Amount) string {
		whole, fraction, hasFraction := strings.Cut(commerce.Toman(n), ".")
		start := 0
		if strings.HasPrefix(whole, "-") {
			start = 1
		}
		for i := len(whole) - 3; i > start; i -= 3 {
			whole = whole[:i] + "٬" + whole[i:]
		}
		if hasFraction {
			whole += "." + fraction
		}
		return persianPrintDigits.Replace(whole)
	},
}).Parse(orderPrintHTML))

func (h *CommerceHandler) orderPrint(surface identity.Surface, label bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		a, ok := h.actor(w, r, surface)
		if !ok {
			return
		}
		ids := []string{r.PathValue("id")}
		if r.Method == http.MethodPost {
			var input struct {
				IDs []string `json:"ids"`
			}
			if !commerceBody(w, r, &input) {
				return
			}
			ids = input.IDs
		}
		docs, err := h.service.ReadOrderPrint(r.Context(), a, ids, label)
		if err != nil {
			commerceError(w, err)
			return
		}
		var html bytes.Buffer
		if err := orderPrintTemplate.Execute(&html, struct {
			Label     bool
			Documents []backoffice.OrderPrint
		}{label, docs}); err != nil {
			commerceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"html": html.String()})
	}
}
