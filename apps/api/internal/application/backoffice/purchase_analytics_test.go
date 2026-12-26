package backoffice

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestPaidPurchaseAnalyticsUsesNetRialAmounts(t *testing.T) {
	now := time.Now()
	p := commerce.Purchase{Number: 1042, Status: "confirmed", ConfirmedAt: &now}
	q := &commerce.Quote{
		UserID: "private-customer-id", Address: commerce.Address{Street: "private-street"},
		Lines:         []commerce.LineSnapshot{{ProductID: "public-product", OfferID: "internal-offer", Name: "کالای نمونه", UnitPrice: 1000, Quantity: 3}},
		ShippingTotal: 500, PackagingTotal: 200,
		Discount: &commerce.DiscountUsage{Allocations: []commerce.DiscountAllocation{
			{Key: couponUnitKey("internal-offer", 0), Amount: 150},
			{Key: couponUnitKey("internal-offer", 1), Amount: 150},
			{Key: couponUnitKey("internal-offer", 2), Amount: 149},
			{Key: "shipping:internal-store", Amount: 40},
		}},
	}
	result := paidPurchaseAnalytics(Workspace{}, p, q)
	if result == nil || result.OrderNumber != "1042" || result.ShippingRial != 460 || len(result.Items) != 2 ||
		result.Items[0].PriceRial != 850 || result.Items[0].Quantity != 2 ||
		result.Items[1].PriceRial != 851 || result.Items[1].Quantity != 1 {
		t.Fatalf("unexpected analytics snapshot: %#v", result)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private-customer", "private-street", "internal-offer", "internal-store", "packaging"} {
		if strings.Contains(string(data), private) {
			t.Fatal("analytics contains data unrelated to e-commerce reporting")
		}
	}
	p.Status = "awaiting-confirmation"
	if paidPurchaseAnalytics(Workspace{}, p, q) != nil {
		t.Fatal("unconfirmed payment was eligible")
	}
	p.Status = "confirmed"
	p.ConfirmedAt = nil
	if paidPurchaseAnalytics(Workspace{}, p, q) != nil {
		t.Fatal("purchase lacked server confirmation")
	}
	p.ConfirmedAt = &now
	p.VitrineID = "independent-vitrine"
	if paidPurchaseAnalytics(Workspace{}, p, q) != nil {
		t.Fatal("independent vitrine was eligible for the main site's tag")
	}
}
