package backoffice

import (
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestCarbonInvoicePreservesRialTotalAndPerUnitDiscount(t *testing.T) {
	listPrice := commerce.Amount(1000)
	q := &commerce.Quote{
		Lines:          []commerce.LineSnapshot{{OfferID: "offer", ProductID: "product", Name: "کالای آزمایشی", Quantity: 2, UnitPrice: 900, ReferenceUnitPrice: &listPrice}},
		Shipments:      []commerce.ShipmentSnapshot{{StoreID: "shop", Method: commerce.ShippingMethod{Fee: 200}}},
		PackagingTotal: 50,
		Total:          2015,
		Discount: &commerce.DiscountUsage{Amount: 35, Allocations: []commerce.DiscountAllocation{
			{Key: "item:offer:000", Amount: 10}, {Key: "item:offer:001", Amount: 15}, {Key: "shipping:shop", Amount: 10},
		}},
	}
	p := &commerce.Purchase{UserID: "buyer", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	w := &Workspace{Users: []User{{ID: "buyer", Name: "خریدار نمونه", Phone: "09000000001"}}}
	a := &commerce.GatewayAttempt{ProviderAmount: int64(q.Total), Connection: commerce.GatewaySettings{Values: map[string]string{"send_payer_mobile": "true"}}}
	data, ok := carbonInvoice(w, q, p, a)
	if !ok {
		t.Fatal("valid invoice rejected")
	}
	lines := data["items"].([]carbonItem)
	if len(lines) != 4 || lines[0].UnitPrice != "1000" || lines[0].UnitDiscount != "110" || lines[1].UnitDiscount != "115" ||
		lines[2].UnitPrice != "200" || lines[2].UnitDiscount != "10" || lines[3].UnitPrice != "50" || lines[3].UnitTaxAmount != "0" {
		t.Fatalf("unexpected invoice lines %+v", lines)
	}
	if data["payer_mobile"] != "09000000001" || data["payer_first_name"] != nil || data["payer_national_code"] != nil {
		t.Fatal("only the payer fields required by this contract should be included")
	}
	a.ProviderAmount++
	if _, ok := carbonInvoice(w, q, p, a); ok {
		t.Fatal("incorrect provider amount accepted")
	}
	q.GatewayMarkup, a.Markup, a.ProviderAmount = 100, 100, 2115
	data, ok = carbonInvoice(w, q, p, a)
	if !ok {
		t.Fatal("invoice with gateway markup was rejected")
	}
	lines = data["items"].([]carbonItem)
	if len(lines) != 5 || lines[4].Reference != "gateway-markup" || lines[4].UnitPrice != "100" {
		t.Fatalf("missing gateway markup invoice line: %+v", lines)
	}
}

func TestGatewayProductScopeIntersectionAndLegacyDefault(t *testing.T) {
	w := Workspace{Commerce: &commerce.State{StorePayments: map[string]commerce.StorePaymentPolicy{
		"first":  {GatewayProducts: map[string][]string{"gateway:torobpay": {"a"}, "gateway:zibal": {"b"}}},
		"second": {GatewayProducts: map[string][]string{"gateway:torobpay": {"c"}}},
	}}}
	torob := commerce.PaymentMethod{ID: "gateway:torobpay", GatewayProvider: "torobpay"}
	zibal := commerce.PaymentMethod{ID: "gateway:zibal", GatewayProvider: "zibal"}
	q := commerce.Quote{Lines: []commerce.LineSnapshot{{StoreID: "first", ProductID: "a"}, {StoreID: "first", ProductID: "b"}}, PaymentMethod: torob}
	if storesAllowQuotePayment(w, q) {
		t.Fatal("mixed product scope accepted for TorobPay")
	}
	q.PaymentMethod = zibal
	if storesAllowQuotePayment(w, q) {
		t.Fatal("mixed product scope accepted for Zibal")
	}
	q.Lines = []commerce.LineSnapshot{{StoreID: "first", ProductID: "a"}, {StoreID: "second", ProductID: "a"}}
	q.PaymentMethod = torob
	if storesAllowQuotePayment(w, q) {
		t.Fatal("same product bypassed the second store's scope")
	}
	delete(w.Commerce.StorePayments["second"].GatewayProducts, "gateway:torobpay")
	if !storesAllowQuotePayment(w, q) {
		t.Fatal("empty product scope must cover the entire store")
	}
}
