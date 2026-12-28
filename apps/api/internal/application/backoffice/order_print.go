package backoffice

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

var ErrSenderAddressIncomplete = errors.New("sender_address_incomplete")

type PrintParty struct {
	Name, Phone, Email, Province, City, Address, PostalCode, HouseNumber, Unit string
}

type PrintInvoiceLine struct {
	Name, Variant, Seller string
	Quantity              int
	Unit, Discount, Total commerce.Amount
}

type PrintShipment struct {
	Seller, Method string
	Collect        bool
	Fee            commerce.Amount
}

type OrderPrint struct {
	Number, ShipmentNumber, PaymentMethod        string
	Date                                         time.Time
	Platform, Buyer, Recipient                   PrintParty
	Sellers                                      []PrintParty
	Shipments                                    []PrintShipment
	Lines                                        []PrintInvoiceLine
	Subtotal, Shipping, Packaging, Coupon, Total commerce.Amount
	GatewayMarkup                                commerce.Amount
	SellerCopy                                   bool
}

func purchaseCanPrint(p *commerce.Purchase) bool {
	return p != nil && p.Number > 0 && p.Status == "confirmed" && p.ConfirmedAt != nil && p.OrderState != "cancelled" && p.Replacement == nil
}

func sellerOrderCanPrint(o *orders.Order, p *commerce.Purchase) bool {
	return purchaseCanPrint(p) && o.Status != "cancelled" && o.Status != "superseded" && o.OrderStatus != "cancelled"
}

// ReadOrderPrint resolves the authorized view before selecting fields for the document.
// Seller IDs are shipment IDs, never the ID of the buyer's entire purchase.
func (s *Service) ReadOrderPrint(ctx context.Context, actor identity.User, ids []string, label bool) ([]OrderPrint, error) {
	if len(ids) == 0 || len(ids) > 50 || (actor.Surface != identity.SurfaceBackoffice && len(ids) != 1) {
		return nil, ErrInvalid
	}
	for _, id := range ids {
		if strings.TrimSpace(id) == "" || !textBound(id, 128) {
			return nil, ErrInvalid
		}
	}
	w, err := s.repository.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	switch actor.Surface {
	case identity.SurfaceCustomer:
		err = customerActor(w, actor)
	case identity.SurfaceBackoffice:
		_, err = orderWorkspaceActor(w, actor)
	case identity.SurfaceSeller:
		_, err = catalogActor(w, actor)
	default:
		err = ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	if label && actor.Surface != identity.SurfaceSeller {
		return nil, ErrForbidden
	}
	result := make([]OrderPrint, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		var purchase *commerce.Purchase
		var shipment *orders.Order
		if actor.Surface == identity.SurfaceSeller {
			shipment, purchase, err = liveOrder(&w, id)
			if err == nil {
				_, err = orderAccess(w, actor, *shipment, *purchase)
			}
			if err == nil && !sellerOrderCanPrint(shipment, purchase) {
				err = ErrConflict
			}
		} else {
			purchase, err = requestPurchase(&w, id)
			if err == nil && actor.Surface == identity.SurfaceCustomer && purchase.UserID != actor.ID {
				err = ErrNotFound
			}
		}
		if err != nil {
			return nil, err
		}
		if !purchaseCanPrint(purchase) {
			return nil, ErrConflict
		}
		if seen[purchase.ID] {
			continue
		}
		seen[purchase.ID] = true
		q := findQuote(w.Commerce, purchase.QuoteID)
		if q == nil || q.PurchaseID != "" && q.PurchaseID != purchase.ID {
			return nil, ErrNotFound
		}
		print := buildOrderPrint(&w, purchase, q, shipment, label, actor.Surface == identity.SurfaceCustomer)
		if label {
			if print.Recipient.Name == "" || print.Recipient.Address == "" || print.Recipient.PostalCode == "" || print.Recipient.Phone == "" {
				return nil, ErrAddressIncomplete
			}
			if len(print.Sellers) != 1 || strings.TrimSpace(print.Sellers[0].Address) == "" {
				return nil, ErrSenderAddressIncomplete
			}
		} else if len(print.Lines) == 0 {
			return nil, ErrNotFound
		}
		result = append(result, print)
	}
	return result, nil
}

func buildOrderPrint(w *Workspace, purchase *commerce.Purchase, q *commerce.Quote, shipment *orders.Order, label, customer bool) OrderPrint {
	a := q.Address
	recipient := PrintParty{
		Name: a.Recipient, Phone: a.Phone, Province: a.Province, City: a.City,
		Address: strings.TrimSpace(a.FullAddress), PostalCode: a.PostalCode, HouseNumber: a.HouseNumber, Unit: a.Unit,
	}
	if recipient.Address == "" {
		recipient.Address = strings.TrimSpace(a.Street)
	}
	business := w.Commerce.Settings.Business
	v := OrderPrint{
		Number: strconv.FormatInt(purchase.Number, 10), Date: purchase.CreatedAt,
		Platform: PrintParty{Name: business.Name, Phone: business.SupportPhone, Email: business.SupportEmail},
		Buyer:    PrintParty{Name: recipient.Name}, Recipient: recipient, SellerCopy: shipment != nil,
	}
	if strings.TrimSpace(v.Platform.Name) == "" {
		v.Platform.Name = "چریوا"
	}
	if !label {
		for _, user := range w.Users {
			if user.ID != purchase.UserID {
				continue
			}
			if user.Name != "" {
				v.Buyer.Name = user.Name
			}
			// A seller needs the shipping contact, not the buyer's separate account number.
			if shipment == nil {
				v.Buyer.Phone = user.Phone
			}
			break
		}
	}
	if shipment != nil {
		number := recordNumber(w, "order", shipment.ID)
		if number > 0 {
			v.ShipmentNumber = strconv.FormatInt(number, 10)
		}
	}
	sellerByID := map[string]string{}
	for _, ship := range q.Shipments {
		if shipment != nil && ship.StoreID != shipment.StoreID {
			continue
		}
		seller := printSeller(w, ship.StoreID, ship.StoreName)
		if _, seen := sellerByID[ship.StoreID]; !seen {
			v.Sellers = append(v.Sellers, seller)
			sellerByID[ship.StoreID] = seller.Name
		}
		v.Packaging += ship.PackagingFee
		method := ship.Method
		v.Shipments = append(v.Shipments, PrintShipment{Seller: seller.Name, Method: method.Name, Collect: method.CollectionMode == "collect", Fee: method.Fee})
		if method.CollectionMode != "collect" {
			v.Shipping += method.Fee
		}
	}
	if label {
		if len(v.Sellers) == 0 && shipment != nil {
			v.Sellers = append(v.Sellers, printSeller(w, shipment.StoreID, shipment.StoreDisplayName))
		}
		return v
	}
	v.PaymentMethod = q.PaymentMethod.Name
	var defs map[string]catalog.AttributeDefinition
	if customer {
		defs = definitions(*w)
	}
	for _, line := range q.Lines {
		if shipment != nil && line.StoreID != shipment.StoreID {
			continue
		}
		name, ok := sellerByID[line.StoreID]
		if !ok {
			store := printSeller(w, line.StoreID, "")
			v.Sellers = append(v.Sellers, store)
			sellerByID[line.StoreID] = store.Name
			name = store.Name
		}
		variant := line.VariantLabel
		if customer {
			variant = line.DisplayVariantLabel
			if variant == "" {
				variant = historicalCustomerLabel(defs, line.VariantLabel)
			}
		}
		docLine := PrintInvoiceLine{
			Name: line.Name, Variant: variant, Seller: name, Quantity: line.Quantity,
			Unit: line.UnitPrice, Total: line.UnitPrice * commerce.Amount(line.Quantity),
		}
		if line.DirectDiscount != nil {
			docLine.Discount = *line.DirectDiscount
		}
		v.Subtotal += docLine.Total
		v.Lines = append(v.Lines, docLine)
	}
	if q.Discount != nil {
		if shipment == nil {
			v.Coupon = q.Discount.Amount
		} else {
			for _, a := range q.Discount.Allocations {
				if a.StoreID == shipment.StoreID {
					v.Coupon += a.Amount
				}
			}
		}
	}
	v.Total = v.Subtotal + v.Shipping + v.Packaging - v.Coupon
	if shipment == nil {
		v.Subtotal, v.Shipping, v.Packaging, v.Total = q.Subtotal, q.ShippingTotal, q.PackagingTotal, q.Total+q.GatewayMarkup
		v.GatewayMarkup = q.GatewayMarkup
	}
	return v
}

func printSeller(w *Workspace, id, orderName string) PrintParty {
	out := PrintParty{Name: orderName}
	for _, store := range w.Stores {
		if store.ID != id {
			continue
		}
		if out.Name == "" {
			out.Name = store.Name
		}
		out.City = store.City
		if p := store.Profile; p != nil {
			out.Province, out.Address, out.PostalCode = p.Province, p.Address, p.PostalCode
			out.Phone, out.Email = p.Phone, p.Email
			if out.Phone == "" {
				out.Phone = p.Mobile
			}
		}
		break
	}
	if out.Name == "" {
		out.Name = "فروشگاه سفارش"
	}
	return out
}
