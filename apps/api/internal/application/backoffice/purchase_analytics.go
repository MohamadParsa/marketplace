package backoffice

import (
	"strconv"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

// PurchaseAnalytics contains only public catalog fields and the confirmed merchandise
// and shipping amounts in rials. It is returned only to the customer in payment flows.
type PurchaseAnalytics struct {
	OrderNumber  string                  `json:"order_number"`
	ShippingRial commerce.Amount         `json:"shipping_rial"`
	Items        []PurchaseAnalyticsItem `json:"items"`
}

type PurchaseAnalyticsItem struct {
	ProductID string          `json:"product_id"`
	Name      string          `json:"name"`
	Category  string          `json:"category,omitempty"`
	PriceRial commerce.Amount `json:"price_rial"`
	Quantity  int             `json:"quantity"`
}

func paidPurchaseAnalytics(w Workspace, p commerce.Purchase, q *commerce.Quote) *PurchaseAnalytics {
	if p.ConfirmedAt == nil || p.Status != "confirmed" || p.Replacement != nil || p.Number <= 0 ||
		p.VitrineID != "" || q == nil || len(q.Lines) == 0 {
		return nil
	}
	out := &PurchaseAnalytics{OrderNumber: strconv.FormatInt(p.Number, 10), ShippingRial: q.ShippingTotal}
	discounts := map[string]commerce.Amount{}
	if q.Discount != nil {
		for _, allocation := range q.Discount.Allocations {
			if strings.HasPrefix(allocation.Key, "shipping:") {
				out.ShippingRial -= allocation.Amount
			} else {
				discounts[allocation.Key] += allocation.Amount
			}
		}
	}
	out.ShippingRial = max(0, out.ShippingRial)
	for _, line := range q.Lines {
		if line.ProductID == "" || line.Name == "" || line.Quantity <= 0 || line.Quantity > 99 || line.UnitPrice < 0 {
			return nil
		}
		item := PurchaseAnalyticsItem{
			ProductID: line.ProductID, Name: line.Name, PriceRial: line.UnitPrice, Quantity: line.Quantity,
		}
		if product, err := findProduct(&w, line.ProductID); err == nil {
			if category := publicCategory(w, product.CategoryID); category != nil {
				item.Category = category.Name
			}
		}
		if len(discounts) == 0 {
			out.Items = append(out.Items, item)
			continue
		}
		group := make(map[commerce.Amount]int)
		for unit := 0; unit < line.Quantity; unit++ {
			price := max(0, line.UnitPrice-discounts[couponUnitKey(line.OfferID, unit)])
			if index, exists := group[price]; exists {
				out.Items[index].Quantity++
				continue
			}
			group[price] = len(out.Items)
			out.Items = append(out.Items, PurchaseAnalyticsItem{
				ProductID: item.ProductID, Name: item.Name, Category: item.Category, PriceRial: price, Quantity: 1,
			})
		}
	}
	return out
}
