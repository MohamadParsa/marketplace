package httptransport

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/boombuler/barcode/code128"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

//go:embed order-print.html
var orderPrintHTML string

type orderPrintFormat string

const (
	printInvoice       orderPrintFormat = "invoice"
	printPostalA5      orderPrintFormat = "postal-a5"
	printPostalThermal orderPrintFormat = "postal-thermal"
)

type orderPrintPage struct {
	Label, Thermal bool
	Documents      []backoffice.OrderPrint
}

type barcodeBar struct{ X, Width int }

type printBarcode struct {
	Width int
	Bars  []barcodeBar
}

func shipmentBarcode(number string) (printBarcode, error) {
	code, err := code128.Encode(number)
	if err != nil {
		return printBarcode{}, err
	}
	const quietZone = 10
	modules := code.Bounds().Dx()
	result := printBarcode{Width: modules + 2*quietZone}
	for x := 0; x < modules; {
		r, _, _, _ := code.At(x, 0).RGBA()
		if r != 0 {
			x++
			continue
		}
		start := x
		for x++; x < modules; x++ {
			r, _, _, _ = code.At(x, 0).RGBA()
			if r != 0 {
				break
			}
		}
		result.Bars = append(result.Bars, barcodeBar{X: start + quietZone, Width: x - start})
	}
	return result, nil
}

var persianPrintDigits = strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹", ".", "٫")
var orderPrintTemplate = template.Must(template.New("order-print").Funcs(template.FuncMap{
	"barcode": shipmentBarcode,
	"digits":  persianPrintDigits.Replace,
	"qty":     func(n int) string { return persianPrintDigits.Replace(strconv.Itoa(n)) },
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

func (h *CommerceHandler) orderPrint(surface identity.Surface, format orderPrintFormat) http.HandlerFunc {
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
		label := format != printInvoice
		docs, err := h.service.ReadOrderPrint(r.Context(), a, ids, label)
		if err != nil {
			commerceError(w, err)
			return
		}
		var html bytes.Buffer
		if err := orderPrintTemplate.Execute(&html, orderPrintPage{
			Label: label, Thermal: format == printPostalThermal, Documents: docs,
		}); err != nil {
			commerceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"html": html.String()})
	}
}
