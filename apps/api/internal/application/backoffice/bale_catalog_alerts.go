package backoffice

import (
	"fmt"
	"math/big"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type baleStockKey struct{ Product, Variant, Store string }
type baleStockLevels struct {
	global, store bool
	totals        map[baleStockKey]int64
}

func snapshotBaleStock(w *Workspace) baleStockLevels {
	state := baleStockLevels{global: baleEventEnabled(w, BaleStockGlobalZero), store: baleEventEnabled(w, BaleStockStoreZero)}
	if !state.global && !state.store {
		return state
	}
	state.totals = map[baleStockKey]int64{}
	for _, o := range w.Offers {
		if o.Stock <= 0 {
			continue
		}
		if state.global {
			state.totals[baleStockKey{Product: o.ProductID, Variant: o.VariantID}] += int64(o.Stock)
		}
		if state.store {
			state.totals[baleStockKey{Product: o.ProductID, Variant: o.VariantID, Store: o.StoreID}] += int64(o.Stock)
		}
	}
	return state
}

func enqueueBaleStockChanges(w *Workspace, before baleStockLevels, eventID string, now time.Time) {
	if len(before.totals) == 0 {
		return
	}
	after := snapshotBaleStock(w)
	var zero []baleStockKey
	for k := range before.totals {
		if after.totals[k] == 0 {
			zero = append(zero, k)
		}
	}
	slices.SortFunc(zero, func(a, b baleStockKey) int {
		for _, cmp := range []int{strings.Compare(a.Product, b.Product), strings.Compare(a.Variant, b.Variant), strings.Compare(a.Store, b.Store)} {
			if cmp != 0 {
				return cmp
			}
		}
		return 0
	})
	for _, k := range zero {
		event, label := BaleStockGlobalZero, "موجودی تنوع در همهٔ فروشگاه‌ها صفر شد."
		if k.Store != "" {
			event, label = BaleStockStoreZero, "موجودی تنوع در یک فروشگاه صفر شد."
		}
		body := "چریوا\n" + label + "\n" + baleCatalogSummary(w, k.Product, k.Variant, k.Store)
		enqueueBaleNotice(w, eventID+":"+event+":"+k.Product+":"+k.Variant+":"+k.Store, event, body, "/products/"+url.PathEscape(k.Product), 0, now)
	}
}

func baleCatalogSummary(w *Workspace, product, variant, store string) string {
	name, sku, seller := product, variant, store
	if p, err := findProduct(w, product); err == nil {
		name = p.Name
	}
	for _, v := range w.Variants {
		if v.ID == variant && v.ProductID == product && v.SKU != "" {
			sku = v.SKU
			break
		}
	}
	for _, s := range w.Stores {
		if s.ID == store && s.Name != "" {
			seller = s.Name
			break
		}
	}
	line := "محصول: " + baleCatalogLabel(name, 160)
	if sku != "" {
		line += "\nتنوع: " + baleCatalogLabel(sku, 100)
	}
	if seller != "" {
		line += "\nفروشگاه: " + baleCatalogLabel(seller, 120)
	}
	return line
}
func baleCatalogLabel(value string, limit int) string {
	clean := []rune(strings.Join(strings.Fields(value), " "))
	if len(clean) > limit {
		return string(clean[:limit]) + "…"
	}
	return string(clean)
}

func enqueueBaleOfferOutliers(w *Workspace, o catalog.Offer, e OfferEvaluation, id string, pending bool, now time.Time) {
	high, low, discount := baleEventEnabled(w, BalePriceHigh), baleEventEnabled(w, BalePriceLow), baleEventEnabled(w, BaleDiscountOutlier)
	if !high && !low && !discount {
		return
	}
	message := "چریوا\n" + baleCatalogSummary(w, o.ProductID, o.VariantID, o.StoreID)
	if pending {
		message += "\nپیشنهاد در انتظار بررسی است."
	}
	link := "/products/" + url.PathEscape(o.ProductID)
	if e.PriceReview && e.ReferenceCount > 0 && (high || low) {
		sum, ok := new(big.Int).SetString(e.ReferenceSum, 10)
		if ok {
			base := new(big.Int).Mul(big.NewInt(offerBase(o)), big.NewInt(e.ReferenceCount))
			event, label := BalePriceHigh, "قیمت پایه بالاتر از محدودهٔ مجاز است."
			if base.Cmp(sum) < 0 {
				event, label = BalePriceLow, "قیمت پایه پایین‌تر از محدودهٔ مجاز است."
			}
			detail := fmt.Sprintf("\n%s\nقیمت پایه: %s تومان · تلورانس: %g٪", label, commerce.Toman(commerce.Amount(offerBase(o))), float64(e.Controls.PriceToleranceBPS)/100)
			enqueueBaleNotice(w, id+":"+event, event, message+detail, link, 0, now)
		}
	}
	if discount && e.DiscountReview {
		detail := fmt.Sprintf("\nتخفیف از سقف مجاز بیشتر است.\nقیمت پایه: %s تومان · قیمت با تخفیف: %s تومان · سقف تخفیف: %g٪",
			commerce.Toman(commerce.Amount(offerBase(o))), commerce.Toman(commerce.Amount(o.Price)), float64(e.Controls.DiscountToleranceBPS)/100)
		enqueueBaleNotice(w, id+":"+BaleDiscountOutlier, BaleDiscountOutlier, message+detail, link, 0, now)
	}
}

type baleAdminPriceChange struct {
	old     catalog.Offer
	enabled bool
}

func adminBalePriceBefore(w *Workspace, a identity.User, c Command) baleAdminPriceChange {
	if a.Surface != identity.SurfaceBackoffice || c.Offer == nil || (c.Action != "offer.create" && c.Action != "offer.update" && c.Action != "offer.price.update") ||
		c.Offer.Price == nil && c.Offer.RegularPrice == nil ||
		!(baleEventEnabled(w, BalePriceHigh) || baleEventEnabled(w, BalePriceLow) || baleEventEnabled(w, BaleDiscountOutlier)) {
		return baleAdminPriceChange{}
	}
	for _, o := range w.Offers {
		if o.ID == c.Target {
			return baleAdminPriceChange{old: o, enabled: true}
		}
	}
	return baleAdminPriceChange{enabled: c.Action == "offer.create"}
}

func enqueueAdminBalePriceChange(w *Workspace, before baleAdminPriceChange, c Command, id string, now time.Time) {
	if !before.enabled {
		return
	}
	target := c.Target
	if c.Action == "offer.create" {
		target = id
	}
	for _, o := range w.Offers {
		if o.ID == target && (o.Price != before.old.Price || o.RegularPrice != before.old.RegularPrice) {
			enqueueBaleOfferOutliers(w, o, evaluateSellerOffer(*w, o), id, false, now)
			return
		}
	}
}
