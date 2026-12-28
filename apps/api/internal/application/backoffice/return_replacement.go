package backoffice

import (
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

func returnReplacementOffers(w Workspace, original orders.Order, item orders.Item) []ReturnOfferOption {
	if item.VariantID == "" {
		return nil
	}
	var options []ReturnOfferOption
	for _, offer := range w.Offers {
		if offer.ProductID != item.ProductID || offer.VariantID != item.VariantID || offer.Stock <= offer.Reserved {
			continue
		}
		for _, store := range w.Stores {
			if store.ID == offer.StoreID && store.Active {
				option := ReturnOfferOption{ID: offer.ID, Store: store.Name, Stock: offer.Stock - offer.Reserved}
				if store.ID == original.StoreID {
					options = append([]ReturnOfferOption{option}, options...)
				} else {
					options = append(options, option)
				}
				break
			}
		}
	}
	return options
}

// A replacement is an independent fulfillment purchase with no payable goods or shipping.
// The source order, settlement and wallet histories are not rewritten.
func createReturnReplacement(w *Workspace, parent *commerce.Purchase, r *commerce.OrderRequest, line *commerce.OrderRequestItem, original orders.Order, item orders.Item, in ReturnItemInput, now time.Time, op string) error {
	if paymentRefundPending(w.Commerce, parent.ID) {
		return ErrConflict
	}
	units, err := returnUnitSelection(line.Return, in.Quantity, returnUnitAvailable)
	if err != nil {
		return err
	}
	options := returnReplacementOffers(*w, original, item)
	optionIndex := slices.IndexFunc(options, func(v ReturnOfferOption) bool { return v.ID == in.OfferID })
	if optionIndex < 0 || options[optionIndex].Stock < in.Quantity {
		return ErrConflict
	}
	offerIndex := -1
	for i := range w.Offers {
		if w.Offers[i].ID == in.OfferID {
			offerIndex = i
			break
		}
	}
	if offerIndex < 0 {
		return ErrConflict
	}
	offer := &w.Offers[offerIndex]
	var cost *commerce.Amount
	if strings.TrimSpace(in.SupplyCostToman) != "" {
		value, err := commerce.ParseToman(normalizeDigits(in.SupplyCostToman))
		if err != nil {
			return ErrInvalid
		}
		cost = &value
	}
	if offer.StoreID != original.StoreID && cost == nil {
		return ErrInvalid
	}
	if !textBound(in.ShippingMethod, 120) {
		return ErrInvalid
	}
	shipmentName := strings.TrimSpace(in.ShippingMethod)
	if shipmentName == "" && offer.StoreID == original.StoreID {
		shipmentName = original.ShippingMethod
	}
	if shipmentName == "" {
		return ErrInvalid
	}

	c := w.Commerce
	initial := findQuote(c, parent.QuoteID)
	if initial == nil {
		return ErrConflict
	}
	sourceUnits := make([]int, 0, len(units))
	for _, i := range units {
		sourceUnits = append(sourceUnits, line.Return.Units[i].Index)
		line.Return.Units[i].ReplacementID = op
	}
	p := commerce.Purchase{ID: op, VitrineID: parent.VitrineID, VitrineName: parent.VitrineName, VitrineHost: parent.VitrineHost, UserID: parent.UserID, QuoteID: op + ":quote", Number: c.NextPurchaseNumber,
		Status: "confirmed", Version: 1, CreatedAt: now, ConfirmedAt: &now,
		Replacement: &commerce.ReplacementOrder{PurchaseID: parent.ID, RequestID: r.ID, OrderID: original.ID,
			ItemID: item.ID, UnitIndices: sourceUnits, StoreID: offer.StoreID, ShippingPayer: line.Return.ReplacementShippingPayer, SupplyCost: cost},
	}
	if p.Number < 1 || p.Number == 9223372036854775807 {
		return ErrConflict
	}
	q := commerce.Quote{ID: p.QuoteID, UserID: p.UserID, PurchaseID: p.ID, Status: "consumed", Address: initial.Address,
		CreatedAt: now, AcceptedAt: &now, PaymentMethod: commerce.PaymentMethod{ID: "return-replacement", Name: "جایگزین مرجوعی"},
		Lines: []commerce.LineSnapshot{{OfferID: offer.ID, ProductID: offer.ProductID, VariantID: offer.VariantID,
			StoreID: offer.StoreID, Name: item.Name, VariantLabel: item.VariantLabel, DisplayVariantLabel: item.DisplayVariantLabel,
			Quantity: in.Quantity, OfferVersion: offer.Version}},
		Shipments: []commerce.ShipmentSnapshot{{StoreID: offer.StoreID, StoreName: options[optionIndex].Store,
			Method: commerce.ShippingMethod{Name: shipmentName, DispatchIdentifier: "tracking"}}},
	}
	offer.Stock -= in.Quantity
	offer.Version++
	c.NextPurchaseNumber++
	c.Quotes = append(c.Quotes, q)
	syncPurchaseOrders(w, &p, q, now)
	for i := range w.Orders {
		o := &w.Orders[i]
		if o.CheckoutID != p.ID {
			continue
		}
		o.Status, o.Payment = "awaiting-supply", "paid"
		for j := range o.Items {
			o.Items[j].Status = "awaiting-supply"
		}
	}
	refreshPurchaseOrderState(w, &p)
	recordPurchaseEvent(&p, identity.User{}, "return.replacement-created", now)
	p.Events[len(p.Events)-1].RequestID = r.ID
	c.Purchases = append(c.Purchases, p)
	w.Purchases = append(w.Purchases, PurchaseOwner{PurchaseID: p.ID, UserID: p.UserID})
	return nil
}

func releaseReplacementUnits(c *commerce.State, replacement *commerce.Purchase) error {
	link := replacement.Replacement
	r := findOrderRequest(c, link.RequestID)
	parent := findPurchase(c, link.PurchaseID)
	if r == nil || parent == nil {
		return ErrConflict
	}
	line, err := caseReturnLine(r, link.OrderID, link.ItemID)
	if err != nil || line.Return == nil {
		return ErrConflict
	}
	released := 0
	for i := range line.Return.Units {
		unit := &line.Return.Units[i]
		if unit.ReplacementID == replacement.ID && slices.Contains(link.UnitIndices, unit.Index) {
			unit.ReplacementID = ""
			released++
		}
	}
	if released != len(link.UnitIndices) {
		return ErrConflict
	}
	r.Version++
	parent.Version++
	return nil
}
