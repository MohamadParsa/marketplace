package httptransport

import (
	"bytes"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestOrderPrintEscapesUserDataAndShowsLogo(t *testing.T) {
	for _, label := range []bool{false, true} {
		var out bytes.Buffer
		if err := orderPrintTemplate.Execute(&out, struct {
			Label     bool
			Documents []backoffice.OrderPrint
		}{label, []backoffice.OrderPrint{{
			Number: "1012", Platform: backoffice.PrintParty{Name: "چریوا"},
			Recipient: backoffice.PrintParty{Name: "مشتری نمونه", Address: `<img src=x onerror=alert(1)>`, PostalCode: "0123456789"},
		}}}); err != nil {
			t.Fatal(err)
		}
		html := out.String()
		if !strings.Contains(html, "data-print-logo") || !strings.Contains(html, "۰۱۲۳۴۵۶۷۸۹") ||
			!strings.Contains(html, "&lt;img src=x") || strings.Contains(html, "<img src=x") {
			t.Fatal("document lacks brand, postal code or escaped recipient data")
		}
	}
}
