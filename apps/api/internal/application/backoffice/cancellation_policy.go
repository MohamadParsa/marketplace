package backoffice

import (
	"errors"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const CancellationPolicyWrite = "catalog.cancellation.set"

var ErrCancellationRestricted = errors.New("voluntary_cancellation_restricted")

func applyCancellationPolicy(w *Workspace, c Command, audit *Audit) error {
	var value *bool
	switch c.Value {
	case "inherit":
	case "on", "off":
		b := c.Value == "on"
		value = &b
	default:
		return ErrInvalid
	}
	set := func(version *int, field **bool) error {
		if *version != c.Version {
			return ErrConflict
		}
		old := "inherit"
		if *field != nil {
			old = "off"
			if **field {
				old = "on"
			}
		}
		audit.Before = map[string]string{"level": c.PolicyLevel, "policy": old}
		audit.After = map[string]string{"level": c.PolicyLevel, "policy": c.Value}
		*field = value
		*version++
		return nil
	}
	switch c.PolicyLevel {
	case "category":
		for i := range w.Categories {
			if w.Categories[i].ID == c.Target {
				return set(&w.Categories[i].Version, &w.Categories[i].WithdrawalBlocked)
			}
		}
	case "product":
		for i := range w.Products {
			if w.Products[i].ID == c.Target {
				return set(&w.Products[i].Version, &w.Products[i].WithdrawalBlocked)
			}
		}
	case "variant":
		for i := range w.Variants {
			if w.Variants[i].ID == c.Target {
				return set(&w.Variants[i].Version, &w.Variants[i].WithdrawalBlocked)
			}
		}
	default:
		return ErrInvalid
	}
	return ErrNotFound
}

func offerCancellation(w Workspace, product, variant string) *catalog.CancellationSnapshot {
	for _, p := range w.Products {
		if p.ID != product {
			continue
		}
		for _, v := range w.Variants {
			if v.ProductID == product && v.ID == variant {
				snapshot := catalog.ResolveCancellation(w.Categories, p, v)
				return &snapshot
			}
		}
	}
	return nil
}

// Existing purchases keep their accepted policy even when renewed after reservation expiry.
func quoteLineCancellation(w Workspace, in QuoteInput, product, variant, offer string) *catalog.CancellationSnapshot {
	if in.PurchaseID != "" && w.Commerce != nil {
		if p := findPurchase(w.Commerce, in.PurchaseID); p != nil {
			if q := findQuote(w.Commerce, p.QuoteID); q != nil {
				for _, l := range q.Lines {
					if l.OfferID == offer {
						return l.Cancellation
					}
				}
			}
		}
	}
	return offerCancellation(w, product, variant)
}

func purchaseWithdrawalRestricted(w Workspace, p commerce.Purchase) bool {
	for _, o := range w.Orders {
		if o.CheckoutID == p.ID && (o.Status == "awaiting-payment" || beforeShipping(o.Status)) {
			for _, item := range o.Items {
				if item.Quantity > item.CancelledQuantity && item.Cancellation.RestrictsWithdrawal() {
					return true
				}
			}
		}
	}
	return false
}
