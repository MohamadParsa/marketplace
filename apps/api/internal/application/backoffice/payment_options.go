package backoffice

import (
	"slices"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func paymentMethodName(m commerce.PaymentMethod) string {
	if m.Kind == "local" && m.Name == "پرداخت محلی" {
		return "پرداخت در محل"
	}
	return m.Name
}

func validPaymentShippingIDs(methods []commerce.ShippingMethod, ids []string) bool {
	if len(ids) > 1000 {
		return false
	}
	available := make(map[string]bool, len(methods))
	for _, m := range methods {
		available[m.ID] = true
	}
	for _, id := range ids {
		if id == "" || !available[id] {
			return false
		}
		delete(available, id)
	}
	return true
}

func paymentAllowsShipping(ids []string, shipments []commerce.ShipmentSnapshot) bool {
	if len(ids) == 0 {
		return true
	}
	if len(shipments) == 0 {
		return false
	}
	for _, shipment := range shipments {
		if !slices.Contains(ids, shipment.Method.ID) {
			return false
		}
	}
	return true
}

func checkoutMethodEligible(w Workspace, m commerce.PaymentMethod, q commerce.Quote) bool {
	return paymentAllowsShipping(m.ShippingMethodIDs, q.Shipments) && methodEligible(w, m, q.Lines, q.Total)
}
