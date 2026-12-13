package backoffice

import (
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const (
	GoldRead                = "gold-pricing.read"
	GoldRatesWrite          = "gold-pricing.rates.write"
	GoldPoliciesWrite       = "gold-pricing.policies.write"
	GoldProfilesWrite       = "gold-pricing.profiles.write"
	GoldSellerProfilesWrite = "gold-pricing.profiles.write"
)

const (
	goldGrams   = "grams"
	goldCoin    = "coin"
	goldChoice  = "choice"
	goldFixed   = "fixed"
	goldFormula = "formula"
)

type GoldRate struct {
	Key       string    `json:"key"`
	Version   int       `json:"version"`
	Amount    int64     `json:"amount_rial"`
	At        time.Time `json:"at"`
	ExpiresAt time.Time `json:"expires_at"`
	Actor     string    `json:"actor,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	Revoked   bool      `json:"revoked,omitempty"`
}

type GoldRow struct {
	Label  string `json:"label"`
	Basis  string `json:"basis"`
	BPS    int64  `json:"bps,omitempty"`
	Amount int64  `json:"amount_rial,omitempty"`
}

type GoldProfile struct {
	ID                string    `json:"id"`
	Version           int       `json:"version"`
	Name              string    `json:"name"`
	CategoryID        string    `json:"category_id"`
	StoreID           string    `json:"store_id,omitempty"`
	Kind              string    `json:"kind"`
	ReferenceFineness int       `json:"reference_fineness,omitempty"`
	Rows              []GoldRow `json:"rows"`
}

type GoldPolicy struct {
	CategoryID  string `json:"category_id"`
	StoreID     string `json:"store_id,omitempty"`
	Mode        string `json:"mode"`
	AllowCustom bool   `json:"allow_custom"`
}

type GoldPricing struct {
	Revision int64         `json:"revision"`
	Rates    []GoldRate    `json:"rates,omitempty"`
	Profiles []GoldProfile `json:"profiles,omitempty"`
	Policies []GoldPolicy  `json:"policies,omitempty"`
}

func goldFineness(value int) int {
	if value >= 1 && value <= 24 {
		return (value*1000 + 12) / 24
	}
	if value >= 25 && value <= 1000 {
		return value
	}
	return 0
}

func goldRateKey(kind string, fineness int, coin string) string {
	switch kind {
	case goldGrams:
		if fineness = goldFineness(fineness); fineness != 0 && coin == "" {
			return "gram:" + strconv.Itoa(fineness)
		}
	case goldCoin:
		if fineness == 0 && slices.Contains([]string{"quarter", "half", "full", "gram"}, coin) {
			return "coin:" + coin
		}
	}
	return ""
}

func isGoldCategory(w Workspace, category string) bool {
	path := categoryPath(w, category)
	for _, c := range w.Categories {
		if (c.ID == "gsp-cat-884" || c.Slug == "gold") && !c.Archived && path[c.ID] {
			return true
		}
	}
	return false
}

func goldPolicyFor(w Workspace, category, storeID string) GoldPolicy {
	if w.GoldPricing == nil || len(w.GoldPricing.Policies) == 0 {
		return GoldPolicy{Mode: goldChoice}
	}
	seen := map[string]bool{}
	for category != "" && !seen[category] {
		seen[category] = true
		var shared *GoldPolicy
		for i := range w.GoldPricing.Policies {
			p := &w.GoldPricing.Policies[i]
			if p.CategoryID == category {
				if p.StoreID == storeID && storeID != "" {
					return *p
				}
				if p.StoreID == "" {
					shared = p
				}
			}
		}
		if shared != nil {
			return *shared
		}
		parent := ""
		for _, c := range w.Categories {
			if c.ID == category {
				parent = c.ParentID
				break
			}
		}
		category = parent
	}
	return GoldPolicy{Mode: goldChoice}
}

func (g GoldPricing) Profile(id string, version int) (GoldProfile, bool) {
	for _, p := range g.Profiles {
		if p.ID == id && p.Version == version {
			return p, true
		}
	}
	return GoldProfile{}, false
}

// Only the newest version of each key can be active. Revocation and expiry do
// not revive a previously replaced manual rate.
func (g GoldPricing) LatestRate(key string) GoldRate {
	var result GoldRate
	for _, rate := range g.Rates {
		if rate.Key == key && rate.Version > result.Version {
			result = rate
		}
	}
	return result
}

func (g GoldPricing) ReadModel() GoldPricing {
	read := g
	read.Rates = nil
	seen := map[string]bool{}
	for i := len(g.Rates) - 1; i >= 0; i-- {
		rate := g.Rates[i]
		if seen[rate.Key] {
			continue
		}
		seen[rate.Key] = true
		if !rate.Revoked {
			rate.Reason, rate.Actor = "", ""
			read.Rates = append(read.Rates, rate)
		}
	}
	return read
}

func (g GoldPricing) ActiveExpiries() []time.Time {
	result := []time.Time{}
	for _, rate := range g.ReadModel().Rates {
		result = append(result, rate.ExpiresAt)
	}
	return result
}

func (g GoldPricing) currentRate(key string, now time.Time) GoldRate {
	r := g.LatestRate(key)
	if r.Revoked || r.Amount <= 0 || now.Before(r.At) || !now.Before(r.ExpiresAt) {
		return GoldRate{}
	}
	return r
}

// All multiplication uses integer arithmetic. Each priced component is
// rounded half-up to a rial, and each intermediate total is bounded.
func goldRounded(value, multiply, divide int64) (int64, bool) {
	if value < 0 || multiply < 0 || divide <= 0 {
		return 0, false
	}
	n := new(big.Int).Mul(big.NewInt(value), big.NewInt(multiply))
	n.Add(n, big.NewInt(divide/2)).Quo(n, big.NewInt(divide))
	return n.Int64(), n.IsInt64() && n.Cmp(big.NewInt(MaxOfferPrice)) <= 0
}

func priceGold(g GoldPricing, input catalog.GoldOffer, profile GoldProfile, now time.Time) (*catalog.GoldPriceSnapshot, error) {
	if profile.Kind == goldCoin && input.Fineness != 0 {
		return nil, &GoldError{Code: "gold_invalid_spec", Message: "برای نرخ مستقل سکه فقط نوع سکه را مشخص کنید."}
	}
	input.Fineness = goldFineness(input.Fineness)
	key := goldRateKey(profile.Kind, input.Fineness, input.Coin)
	if key == "" || profile.Kind == goldGrams && (input.WeightMG < 1 || input.WeightMG > 1000000000) ||
		profile.Kind == goldCoin && input.WeightMG != 0 {
		return nil, &GoldError{Code: "gold_invalid_spec", Message: "وزن خالص و عیار یا نوع سکه را مطابق مبنای پروفایل وارد کنید."}
	}
	rate := g.currentRate(key, now)
	reference := input.Fineness
	if profile.Kind == goldGrams && rate.Version == 0 && profile.ReferenceFineness > 0 {
		reference = profile.ReferenceFineness
		rate = g.currentRate(goldRateKey(goldGrams, reference, ""), now)
	}
	if rate.Version == 0 {
		return nil, &GoldError{Code: "gold_rate_missing", Message: "برای عیار یا نوع سکهٔ انتخاب‌شده نرخ پایهٔ معتبر وجود ندارد."}
	}
	base := rate.Amount
	ok := true
	if profile.Kind == goldGrams {
		base, ok = goldRounded(rate.Amount, input.WeightMG*int64(input.Fineness), 1000*int64(reference))
	}
	if !ok || base < 1 {
		return nil, ErrInvalid
	}
	out := &catalog.GoldPriceSnapshot{GoldOffer: input, RateKey: rate.Key, RateVersion: rate.Version, RateAmount: rate.Amount, BaseAmount: base, Total: base, Parts: []catalog.GoldPricePart{}}
	for _, row := range profile.Rows {
		amount := row.Amount
		if row.Basis != "fixed" {
			basis := base
			if row.Basis == "subtotal" {
				basis = out.Total
			}
			amount, ok = goldRounded(basis, row.BPS, 10000)
		}
		if !ok || amount < 0 || MaxOfferPrice-out.Total < amount {
			return nil, ErrInvalid
		}
		out.Parts = append(out.Parts, catalog.GoldPricePart{Label: row.Label, Basis: row.Basis, Amount: amount})
		out.Total += amount
	}
	return out, nil
}

func goldProfileForOffer(w Workspace, category, storeID string, input *catalog.GoldOffer) (GoldProfile, error) {
	if input == nil || w.GoldPricing == nil || !isGoldCategory(w, category) {
		return GoldProfile{}, ErrInvalid
	}
	p, ok := w.GoldPricing.Profile(input.ProfileID, input.ProfileVersion)
	path := categoryPath(w, category)
	if !ok || p.StoreID != "" && p.StoreID != storeID || !path[p.CategoryID] || path["official-gold-coins"] && p.Kind != goldCoin {
		return GoldProfile{}, &GoldError{Code: "gold_invalid_profile", Message: "این نسخهٔ پروفایل برای دسته یا فروشگاه این عرضه قابل استفاده نیست."}
	}
	return p, nil
}

type GoldError struct {
	Code    string
	Message string
}

func (e *GoldError) Error() string { return e.Message }

func (w Workspace) goldTime() time.Time {
	if !w.goldAt.IsZero() {
		return w.goldAt
	}
	return time.Now()
}

func effectiveGoldOffer(w Workspace, category string, offer catalog.Offer) (catalog.Offer, *catalog.GoldPriceSnapshot) {
	if w.GoldPricing == nil || offer.Gold == nil && len(w.GoldPricing.Policies) == 0 {
		return offer, nil
	}
	mode := goldPolicyFor(w, category, offer.StoreID).Mode
	if offer.Gold == nil && mode != goldFormula {
		return offer, nil
	}
	offer.Price, offer.RegularPrice = 0, 0
	if mode == goldFixed {
		return offer, nil
	}
	p, err := goldProfileForOffer(w, category, offer.StoreID, offer.Gold)
	if err != nil {
		return offer, nil
	}
	value, err := priceGold(*w.GoldPricing, *offer.Gold, p, w.goldTime())
	if err != nil {
		return offer, nil
	}
	offer.Price = value.Total
	return offer, value
}

func goldOfferCommand(w *Workspace, actor identity.User, c Command, id string, now time.Time) (bool, error) {
	if !isProductAction(c.Action) || c.Offer == nil || c.Action == "offer.stock.update" ||
		c.Action == "offer.update" && c.Offer.Price == nil && c.Offer.RegularPrice == nil && c.Offer.Gold == nil {
		return false, nil
	}
	o := catalog.Offer{ID: id, ProductID: c.Offer.ProductID, StoreID: c.Offer.StoreID}
	if c.Action != "offer.create" {
		var err error
		o, err = findOffer(*w, c.Target)
		if err != nil {
			return false, err
		}
	}
	input := c.Offer.Gold
	if o.Gold == nil && input == nil && (w.GoldPricing == nil || len(w.GoldPricing.Policies) == 0) {
		return false, nil
	}
	p, err := findProduct(w, o.ProductID)
	if err != nil {
		return false, err
	}
	policy := goldPolicyFor(*w, p.CategoryID, o.StoreID)
	if input == nil {
		if policy.Mode == goldFormula || o.Gold != nil {
			return true, &GoldError{Code: "gold_formula_required", Message: "روش قیمت‌گذاری این عرضه را از فرم قیمت‌گذاری طلا مشخص کنید."}
		}
		return false, nil
	}
	if !isGoldCategory(*w, p.CategoryID) {
		return true, ErrInvalid
	}
	if actor.Surface == identity.SurfaceSeller && !canStore(*w, actor, o.StoreID, "price") {
		return true, ErrForbidden
	}
	if input.ProfileID == "" {
		if *input != (catalog.GoldOffer{}) || policy.Mode == goldFormula || c.Offer.Price == nil {
			return true, &GoldError{Code: "gold_formula_required", Message: "این عرضه به پروفایل نرخ روز یا مبلغ معتبر قیمت ثابت نیاز دارد."}
		}
	} else {
		if policy.Mode == goldFixed || c.Offer.Price != nil || c.Offer.RegularPrice != nil {
			return true, &GoldError{Code: "gold_fixed_required", Message: "قیمت دستی و قیمت نرخ روز را نمی‌توان هم‌زمان ثبت کرد. سیاست فروشگاه را بررسی کنید."}
		}
		profile, err := goldProfileForOffer(*w, p.CategoryID, o.StoreID, input)
		if err != nil {
			return true, err
		}
		if actor.Surface == identity.SurfaceSeller && profile.StoreID != "" && !policy.AllowCustom {
			return true, ErrForbidden
		}
		if _, err := priceGold(*w.GoldPricing, *input, profile, now); err != nil {
			return true, err
		}
	}
	prepared := *c.Offer
	if input.ProfileID != "" {
		// The catalog validator still checks stock, IDs and optimistic version.
		// The generated value is never persisted as a fixed price.
		placeholder := max(o.Price, 1)
		zero := int64(0)
		prepared.Price, prepared.RegularPrice = &placeholder, &zero
	}
	c.Offer = &prepared
	if input.ProfileID == "" && actor.Surface == identity.SurfaceSeller {
		if err := applyReviewedSellerOffer(w, actor, c, id, now); err != nil {
			return true, err
		}
		// A pending proposal leaves the current formula in effect.
		if slices.ContainsFunc(w.OfferRevisions, func(r OfferRevision) bool { return r.ID == id && r.State == "pending" }) {
			return true, nil
		}
	} else if err := applyProduct(w, c, id); err != nil {
		return true, err
	}
	for i := range w.Offers {
		row := &w.Offers[i]
		if row.ID == o.ID {
			if input.ProfileID == "" {
				row.Gold = nil
			} else {
				value := *input
				value.Fineness = goldFineness(value.Fineness)
				row.Gold, row.Price, row.RegularPrice = &value, o.Price, o.RegularPrice
			}
			break
		}
	}
	return true, nil
}

func validateGoldProfile(p GoldProfile) error {
	if strings.TrimSpace(p.Name) == "" || !textBound(p.Name, 120) || len(p.Rows) > 20 {
		return ErrInvalid
	}
	if p.Kind != goldGrams && (p.Kind != goldCoin || p.ReferenceFineness != 0) {
		return ErrInvalid
	}
	for _, row := range p.Rows {
		if strings.TrimSpace(row.Label) == "" || !textBound(row.Label, 100) {
			return ErrInvalid
		}
		switch row.Basis {
		case "fixed":
			if row.Amount < 0 || row.Amount > MaxOfferPrice || row.BPS != 0 {
				return ErrInvalid
			}
		case "metal", "subtotal":
			if row.BPS < 0 || row.BPS > 10000 || row.Amount != 0 {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	return nil
}
