package orders

import "github.com/cherriva/marketplace/apps/api/internal/domain/shipping"
import "github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
import "time"
import "github.com/cherriva/marketplace/apps/api/internal/domain/catalog"

type Item struct {
	GoldPricing         *catalog.GoldPriceSnapshot    `json:"gold_pricing,omitempty"`
	Cancellation        *catalog.CancellationSnapshot `json:"cancellation,omitempty"`
	CancelledQuantity   int                           `json:"cancelled_quantity,omitempty"`
	ReturnedQuantity    int                           `json:"returned_quantity,omitempty"`
	VariantLabel        string                        `json:"variant_label,omitempty"`
	DisplayVariantLabel string                        `json:"display_variant_label,omitempty"`
	OfferID             string                        `json:"offer_id,omitempty"`
	VariantID           string                        `json:"variant_id,omitempty"`
	Name                string                        `json:"name,omitempty"`
	ID                  string                        `json:"id"`
	ProductID           string                        `json:"product_id"`
	Quantity            int                           `json:"quantity"`
	UnitPrice           int64                         `json:"unit_price"`
	Status              string                        `json:"status"`
}
type Order struct {
	PackagingFee        int64                         `json:"packaging_fee,omitempty"`
	DispatchIdentifier  string                        `json:"dispatch_identifier,omitempty"`
	DispatchIdentifiers []string                      `json:"dispatch_identifiers,omitempty"`
	ProcessingStartedAt *time.Time                    `json:"processing_started_at,omitempty"`
	DispatchedAt        *time.Time                    `json:"dispatched_at,omitempty"`
	DeliveredAt         *time.Time                    `json:"delivered_at,omitempty"`
	OrderStatus         string                        `json:"order_status,omitempty"`
	ShippingTerms       *commerce.ShippingMethod      `json:"shipping_terms,omitempty"`
	Delivery            *shipping.DeliveryPlan        `json:"delivery,omitempty"`
	Preparation         *shipping.PreparationSnapshot `json:"preparation,omitempty"`
	StoreDisplayName    string                        `json:"store_display_name,omitempty"`
	PurchaseNumber      string                        `json:"purchase_number,omitempty"`
	CheckoutID          string                        `json:"checkout_id,omitempty"`
	ShippingFee         int64                         `json:"shipping_fee,omitempty"`
	ShippingMethod      string                        `json:"shipping_method,omitempty"`
	DeliveryFrom        string                        `json:"delivery_from,omitempty"`
	DeliveryTo          string                        `json:"delivery_to,omitempty"`
	ID                  string                        `json:"id"`
	PurchaseID          string                        `json:"purchase_id"`
	StoreID             string                        `json:"store_id"`
	City                string                        `json:"city"`
	Status              string                        `json:"status"`
	Payment             string                        `json:"payment"`
	CreatedAt           string                        `json:"created_at"`
	Items               []Item                        `json:"items"`
	Version             int                           `json:"version"`
	Packages            []string                      `json:"packages"`
}

func (o Order) Total() int64 {
	var total int64
	for _, item := range o.Items {
		total += item.UnitPrice * int64(item.Quantity)
	}
	return total
}
