package backoffice

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

type GoldMutation struct {
	Revision  int64              `json:"revision"`
	Action    string             `json:"action"`
	Rate      *GoldRateInput     `json:"rate,omitempty"`
	Profile   *GoldProfile       `json:"profile,omitempty"`
	Policy    *GoldPolicy        `json:"policy,omitempty"`
	OfferID   string             `json:"offer_id,omitempty"`
	ProductID string             `json:"product_id,omitempty"`
	StoreID   string             `json:"store_id,omitempty"`
	Spec      *catalog.GoldOffer `json:"spec,omitempty"`
}

type GoldRateInput struct {
	Kind      string     `json:"kind"`
	Fineness  int        `json:"fineness,omitempty"`
	Coin      string     `json:"coin,omitempty"`
	Toman     string     `json:"toman,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Reason    string     `json:"reason"`
}

type GoldImpact struct {
	Offers      int      `json:"offers"`
	Unavailable int      `json:"unavailable"`
	Products    []string `json:"products"`
}

type GoldChoice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id,omitempty"`
}

type GoldDirectory struct {
	GoldPricing
	CanRates         bool                `json:"can_rates"`
	CanPolicies      bool                `json:"can_policies"`
	CanProfiles      bool                `json:"can_profiles"`
	Categories       []GoldChoice        `json:"categories"`
	Stores           []GoldChoice        `json:"stores"`
	CustomCategories map[string][]string `json:"custom_categories"`
	OfferPolicy      *GoldPolicy         `json:"offer_policy,omitempty"`
}

type goldRepository interface {
	UpdateGold(context.Context, func(*Workspace) error) error
}

func goldSellerStore(w Workspace, a identity.User, id string) bool {
	for _, st := range w.Stores {
		if st.ID == id {
			return st.Active && (canStore(w, a, id, "read") || canStore(w, a, id, "price"))
		}
	}
	return false
}

func goldProfileEditor(w Workspace, a identity.User, storeID, category string) bool {
	if a.Surface == identity.SurfaceBackoffice {
		return requireCommerceAdmin(w, a, GoldProfilesWrite) == nil
	}
	return w.Access != nil && goldSellerStore(w, a, storeID) &&
		identity.AllowsStore(w.StoreMemberships, w.Access.Roles, w.Access.Grants, a.ID, storeID, GoldSellerProfilesWrite) &&
		goldPolicyFor(w, category, storeID).AllowCustom
}

func goldCategorySale(w Workspace, storeID, category string) bool {
	for _, st := range w.Stores {
		if st.ID == storeID && st.Active && storeHasSale(st, w, category) {
			return true
		}
	}
	return false
}

func goldAuthorized(w Workspace, a identity.User) error {
	if a.Surface == identity.SurfaceBackoffice {
		for _, permission := range []string{GoldRead, GoldRatesWrite, GoldProfilesWrite, GoldPoliciesWrite} {
			if requireCommerceAdmin(w, a, permission) == nil {
				return nil
			}
		}
		return ErrForbidden
	}
	if a.Surface == identity.SurfaceSeller {
		_, err := catalogActor(w, a)
		return err
	}
	return ErrForbidden
}

func (s *Service) ReadGold(ctx context.Context, a identity.User, productID, storeID string) (GoldDirectory, error) {
	w, err := s.repository.Snapshot(ctx)
	if err != nil {
		return GoldDirectory{}, err
	}
	if err = goldAuthorized(w, a); err != nil {
		current, currentErr := catalogActor(w, a)
		if productID == "" || storeID == "" || currentErr != nil || !canStore(w, current, storeID, "price") {
			return GoldDirectory{}, err
		}
	}
	admin := a.Surface == identity.SurfaceBackoffice
	out := GoldDirectory{Categories: []GoldChoice{}, Stores: []GoldChoice{}, CustomCategories: map[string][]string{}}
	out.CanRates = requireCommerceAdmin(w, a, GoldRatesWrite) == nil
	out.CanPolicies = requireCommerceAdmin(w, a, GoldPoliciesWrite) == nil
	out.CanProfiles = requireCommerceAdmin(w, a, GoldProfilesWrite) == nil
	allowedStores := map[string]bool{}
	for _, st := range w.Stores {
		if st.Active && (admin || goldSellerStore(w, a, st.ID)) {
			out.Stores = append(out.Stores, GoldChoice{ID: st.ID, Name: st.Name})
			allowedStores[st.ID] = true
		}
	}
	for _, c := range w.Categories {
		if !c.Archived && isGoldCategory(w, c.ID) && (admin || sellerCatalogCategory(w, a, c.ID)) {
			out.Categories = append(out.Categories, GoldChoice{ID: c.ID, Name: c.Name, ParentID: c.ParentID})
			for _, st := range out.Stores {
				if goldProfileEditor(w, a, st.ID, c.ID) && (admin || goldCategorySale(w, st.ID, c.ID)) {
					out.CustomCategories[st.ID] = append(out.CustomCategories[st.ID], c.ID)
				}
			}
		}
	}
	var category string
	if productID != "" || storeID != "" {
		p, e := findProduct(&w, productID)
		if e != nil || !allowedStores[storeID] || !visibleProduct(w, a, *p) {
			return GoldDirectory{}, ErrForbidden
		}
		if !isGoldCategory(w, p.CategoryID) {
			return out, nil
		}
		category = p.CategoryID
		policy := goldPolicyFor(w, category, storeID)
		out.OfferPolicy = &policy
	}
	if w.GoldPricing == nil {
		return out, nil
	}
	out.Revision = w.GoldPricing.Revision
	for _, p := range w.GoldPricing.Profiles {
		if p.StoreID != "" && (!allowedStores[p.StoreID] && !admin || storeID != "" && storeID != p.StoreID) {
			continue
		}
		if category != "" {
			path := categoryPath(w, category)
			if !path[p.CategoryID] || path["official-gold-coins"] && p.Kind != goldCoin {
				continue
			}
		}
		out.Profiles = append(out.Profiles, p)
	}
	for _, r := range w.GoldPricing.Rates {
		if !admin {
			if r.Version != w.GoldPricing.currentRate(r.Key, s.clock.Now()).Version {
				continue
			}
			r.Actor, r.Reason = "", ""
		}
		out.Rates = append(out.Rates, r)
	}
	if admin && category == "" {
		out.Policies = w.GoldPricing.Policies
	}
	return out, nil
}

func (s *Service) MutateGold(ctx context.Context, a identity.User, in GoldMutation) (any, error) {
	now := s.clock.Now()
	if in.Action == "preview-policy" || in.Action == "preview-offer" {
		w, err := s.repository.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		if in.Action == "preview-policy" {
			if err = requireCommerceAdmin(w, a, GoldPoliciesWrite); err != nil {
				return nil, err
			}
			return goldPolicyImpact(w, in.Policy, now)
		}
		return goldOfferPreview(w, a, in, now)
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return nil, err
	}
	update := s.repository.Update
	if repo, ok := s.repository.(goldRepository); ok {
		update = repo.UpdateGold
	}
	var result any
	err = update(ctx, func(w *Workspace) error {
		if e := goldAuthorized(*w, a); e != nil {
			return e
		}
		next := GoldPricing{}
		if w.GoldPricing != nil {
			next = *w.GoldPricing
		}
		if next.Revision != in.Revision {
			return ErrConflict
		}
		switch in.Action {
		case "publish-rate", "revoke-rate":
			if e := requireCommerceAdmin(*w, a, GoldRatesWrite); e != nil {
				return e
			}
			r, e := editGoldRate(next, in.Rate, in.Action == "revoke-rate", a.ID, now)
			if e != nil {
				return e
			}
			next.Rates = append(slices.Clone(next.Rates), r)
			result = r
		case "save-profile":
			p, e := editGoldProfile(*w, a, next, in.Profile, id)
			if e != nil {
				return e
			}
			next.Profiles = append(slices.Clone(next.Profiles), p)
			result = p
		case "save-policy":
			if e := requireCommerceAdmin(*w, a, GoldPoliciesWrite); e != nil {
				return e
			}
			impact, e := goldPolicyImpact(*w, in.Policy, now)
			if e != nil {
				return e
			}
			next.Policies = goldPoliciesWith(next.Policies, *in.Policy)
			result = impact
		default:
			return ErrInvalid
		}
		next.Revision++
		w.GoldPricing = &next
		return nil
	})
	return result, err
}

func editGoldRate(g GoldPricing, in *GoldRateInput, revoke bool, actor string, now time.Time) (GoldRate, error) {
	if in == nil || !textBound(in.Reason, 500) || strings.TrimSpace(in.Reason) == "" {
		return GoldRate{}, ErrInvalid
	}
	key := goldRateKey(in.Kind, in.Fineness, in.Coin)
	if key == "" {
		return GoldRate{}, ErrInvalid
	}
	last := g.LatestRate(key)
	rate := GoldRate{Key: key, Version: last.Version + 1, Actor: actor, Reason: strings.TrimSpace(in.Reason), At: now, Revoked: revoke}
	if revoke {
		if last.Version == 0 || last.Revoked {
			return GoldRate{}, ErrConflict
		}
		rate.ExpiresAt = now
		return rate, nil
	}
	amount, err := commerce.ParseToman(normalizeDigits(strings.TrimSpace(in.Toman)))
	if err != nil || amount <= 0 {
		return GoldRate{}, ErrInvalid
	}
	rate.Amount = int64(amount)
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("Asia/Tehran", 3*3600+1800)
	}
	local := now.In(loc)
	rate.ExpiresAt = time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, loc)
	if in.ExpiresAt != nil {
		rate.ExpiresAt = *in.ExpiresAt
	}
	if !rate.ExpiresAt.After(now) {
		return GoldRate{}, ErrInvalid
	}
	return rate, nil
}

func editGoldProfile(w Workspace, a identity.User, g GoldPricing, in *GoldProfile, id string) (GoldProfile, error) {
	if in == nil || !isGoldCategory(w, in.CategoryID) || categoryPath(w, in.CategoryID)["official-gold-coins"] && in.Kind != goldCoin {
		return GoldProfile{}, ErrInvalid
	}
	if a.Surface == identity.SurfaceSeller && (in.StoreID == "" || !goldCategorySale(w, in.StoreID, in.CategoryID)) ||
		!goldProfileEditor(w, a, in.StoreID, in.CategoryID) {
		return GoldProfile{}, ErrForbidden
	}
	p := *in
	if p.ReferenceFineness != 0 {
		p.ReferenceFineness = goldFineness(p.ReferenceFineness)
		if p.ReferenceFineness == 0 {
			return GoldProfile{}, ErrInvalid
		}
	}
	if err := validateGoldProfile(p); err != nil {
		return GoldProfile{}, err
	}
	if p.ID == "" && p.Version == 0 {
		p.ID, p.Version = id, 1
		return p, nil
	}
	var latest GoldProfile
	for _, profile := range g.Profiles {
		if profile.ID == p.ID && profile.Version > latest.Version {
			latest = profile
		}
	}
	if latest.Version == 0 || latest.Version != p.Version {
		return GoldProfile{}, ErrConflict
	}
	if latest.StoreID != p.StoreID || !goldProfileEditor(w, a, latest.StoreID, latest.CategoryID) {
		return GoldProfile{}, ErrForbidden
	}
	p.Version++
	return p, nil
}

func goldPoliciesWith(policies []GoldPolicy, next GoldPolicy) []GoldPolicy {
	rows := slices.DeleteFunc(slices.Clone(policies), func(p GoldPolicy) bool {
		return p.CategoryID == next.CategoryID && p.StoreID == next.StoreID
	})
	if next.Mode == "inherit" {
		return rows
	}
	return append(rows, next)
}

func goldPolicyImpact(w Workspace, p *GoldPolicy, now time.Time) (GoldImpact, error) {
	out := GoldImpact{Products: []string{}}
	if p == nil || !isGoldCategory(w, p.CategoryID) || !slices.Contains([]string{goldChoice, goldFixed, goldFormula, "inherit"}, p.Mode) {
		return out, ErrInvalid
	}
	if p.StoreID != "" && !slices.ContainsFunc(w.Stores, func(st store.Store) bool { return st.ID == p.StoreID }) {
		return out, ErrInvalid
	}
	next := GoldPricing{}
	if w.GoldPricing != nil {
		next = *w.GoldPricing
	}
	next.Policies = goldPoliciesWith(next.Policies, *p)
	proposed := w
	proposed.GoldPricing, proposed.goldAt = &next, now
	products := map[string]catalog.Product{}
	for _, product := range w.Products {
		products[product.ID] = product
	}
	for _, offer := range w.Offers {
		product, ok := products[offer.ProductID]
		if !ok || !categoryPath(w, product.CategoryID)[p.CategoryID] ||
			p.StoreID != "" && p.StoreID != offer.StoreID ||
			goldPolicyFor(w, product.CategoryID, offer.StoreID) == goldPolicyFor(proposed, product.CategoryID, offer.StoreID) {
			continue
		}
		out.Offers++
		if priced, _ := effectiveGoldOffer(proposed, product.CategoryID, offer); priced.Price <= 0 {
			out.Unavailable++
			if len(out.Products) < 30 && !slices.Contains(out.Products, product.Name) {
				out.Products = append(out.Products, product.Name)
			}
		}
	}
	return out, nil
}

func goldOfferPreview(w Workspace, a identity.User, in GoldMutation, now time.Time) (any, error) {
	current, err := catalogActor(w, a)
	if err != nil {
		return nil, err
	}
	a = current
	storeID, productID := in.StoreID, in.ProductID
	if in.OfferID != "" {
		offer, err := findOffer(w, in.OfferID)
		if err != nil {
			return nil, ErrForbidden
		}
		storeID, productID = offer.StoreID, offer.ProductID
	} else if !canStore(w, a, storeID, "create") {
		return nil, ErrForbidden
	}
	if !canStore(w, a, storeID, "price") {
		return nil, ErrForbidden
	}
	product, err := findProduct(&w, productID)
	if err != nil || !visibleProduct(w, a, *product) {
		return nil, ErrForbidden
	}
	p, err := goldProfileForOffer(w, product.CategoryID, storeID, in.Spec)
	if err != nil {
		return nil, err
	}
	policy := goldPolicyFor(w, product.CategoryID, storeID)
	if policy.Mode == goldFixed || a.Surface == identity.SurfaceSeller && p.StoreID != "" && !policy.AllowCustom {
		return nil, ErrForbidden
	}
	return priceGold(*w.GoldPricing, *in.Spec, p, now)
}
