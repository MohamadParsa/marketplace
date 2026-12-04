package backoffice

import (
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestPaymentEligibilityForMultipleShipmentMethods(t *testing.T) {
	method := commerce.PaymentMethod{Active: true, AllCategories: true, ShippingMethodIDs: []string{"pickup", "store-courier"}}
	q := commerce.Quote{Shipments: []commerce.ShipmentSnapshot{
		{Method: commerce.ShippingMethod{ID: "pickup"}},
		{Method: commerce.ShippingMethod{ID: "store-courier"}},
	}}
	if !checkoutMethodEligible(Workspace{}, method, q) {
		t.Fatal("eligible handover methods excluded")
	}
	q.Shipments[1].Method.ID = "post"
	if checkoutMethodEligible(Workspace{}, method, q) {
		t.Fatal("one excluded shipment should make the order ineligible")
	}
	method.ShippingMethodIDs = nil
	if !checkoutMethodEligible(Workspace{}, method, q) {
		t.Fatal("empty list should allow all shipping methods")
	}
	if validPaymentShippingIDs([]commerce.ShippingMethod{{ID: "pickup"}}, []string{"pickup", "pickup"}) ||
		validPaymentShippingIDs([]commerce.ShippingMethod{{ID: "pickup"}}, []string{"post"}) {
		t.Fatal("duplicate or unknown shipping method accepted")
	}
}
