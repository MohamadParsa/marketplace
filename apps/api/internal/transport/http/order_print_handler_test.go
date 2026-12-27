package httptransport

import (
	"bytes"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestOrderPrintEscapesUserDataAndShowsLogo(t *testing.T) {
	documents := []backoffice.OrderPrint{{
		Number: "1012", ShipmentNumber: "12345", Platform: backoffice.PrintParty{Name: "چریوا"},
		Sellers:   []backoffice.PrintParty{{Name: "فروشگاه نمونه", Address: "نشانی فرستنده"}},
		Recipient: backoffice.PrintParty{Name: "مشتری نمونه", Address: `<img src=x onerror=alert(1)>`, PostalCode: "0123456789"},
	}}
	for _, tt := range []struct {
		name, size     string
		label, thermal bool
	}{
		{name: "invoice", size: "A4"},
		{name: "A5", size: "A5", label: true},
		{name: "thermal", size: "100mm 50mm", label: true, thermal: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := orderPrintTemplate.Execute(&out, orderPrintPage{tt.label, tt.thermal, documents}); err != nil {
				t.Fatal(err)
			}
			html := out.String()
			for _, expected := range []string{"size: " + tt.size + ";", `<img data-print-logo`, "۰۱۲۳۴۵۶۷۸۹", "&lt;img src=x"} {
				if !strings.Contains(html, expected) {
					t.Errorf("document is missing %q", expected)
				}
			}
			if strings.Contains(html, "<img src=x") {
				t.Error("recipient data was not escaped")
			}
			if strings.Contains(html, "<svg ") != tt.label || strings.Contains(html, `data-print-height-mm="46"`) != tt.thermal {
				t.Error("barcode or thermal print guard appeared on the wrong format")
			}
			if tt.label && (!strings.Contains(html, "۱۲۳۴۵") || !strings.Contains(html, "نشانی فرستنده")) {
				t.Error("missing the shipment number or sender address")
			}
		})
	}
}
