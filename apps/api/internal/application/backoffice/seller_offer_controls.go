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

type SellerOfferControls struct {
	Version              int `json:"version"`
	PriceToleranceBPS    int `json:"price_tolerance_bps"`
	DiscountToleranceBPS int `json:"discount_tolerance_bps"`
}

// The rational mean and integer cross-products avoid rounding at approval boundaries.
type OfferEvaluation struct {
	Controls       SellerOfferControls `json:"controls"`
	ReferenceSum   string              `json:"reference_sum"`
	ReferenceCount int64               `json:"reference_count"`
	PriceReview    bool                `json:"price_review"`
	DiscountReview bool                `json:"discount_review"`
	Fingerprint    string              `json:"fingerprint"`
}

type OfferRevision struct {
	ClearGold            bool             `json:"clear_gold,omitempty"`
	PurchaseCost         *int64           `json:"purchase_cost_rial,omitempty"`
	Stale                bool             `json:"stale,omitempty"`
	ID                   string           `json:"id"`
	OfferID              string           `json:"offer_id"`
	ProductID            string           `json:"product_id"`
	StoreID              string           `json:"store_id"`
	State                string           `json:"state"`
	Price                int64            `json:"price"`
	RegularPrice         int64            `json:"regular_price"`
	PreviousPrice        int64            `json:"previous_price"`
	PreviousRegularPrice int64            `json:"previous_regular_price"`
	BaseOfferVersion     int              `json:"base_offer_version"`
	Version              int              `json:"version"`
	Evaluation           OfferEvaluation  `json:"evaluation"`
	CurrentEvaluation    *OfferEvaluation `json:"current_evaluation,omitempty"`
	ApprovedEvaluation   *OfferEvaluation `json:"approved_evaluation,omitempty"`
	SubmittedBy          string           `json:"submitted_by"`
	SubmittedAt          time.Time        `json:"submitted_at"`
	ReviewedBy           string           `json:"reviewed_by,omitempty"`
	ReviewedAt           *time.Time       `json:"reviewed_at,omitempty"`
	Reason               string           `json:"reason,omitempty"`
}

func offerControls(w Workspace) SellerOfferControls {
	if w.SellerOfferControls != nil {
		return *w.SellerOfferControls
	}
	return SellerOfferControls{}
}
func isOfferControlAction(action string) bool {
	return action == "settings.seller-offers.set" || action == "offer.review.approve" || action == "offer.review.reject"
}
func authorizeOfferControl(a identity.User, action string) error {
	if a.Surface != identity.SurfaceBackoffice || a.Role != identity.RoleSuperAdmin {
		return ErrForbidden
	}
	return nil
}
func offerBase(o catalog.Offer) int64 {
	if o.RegularPrice > o.Price {
		return o.RegularPrice
	}
	return o.Price
}
func evaluateSellerOffer(w Workspace, candidate catalog.Offer) OfferEvaluation {
	e := OfferEvaluation{Controls: offerControls(w), ReferenceSum: "0"}
	sum := new(big.Int)
	references := []catalog.Offer{}
	p, err := findProduct(&w, candidate.ProductID)
	if err == nil && p.Status == "published" && publicCategory(w, p.CategoryID) != nil && validBrand(w, p.BrandID) {
		for _, o := range publicOffers(w, *p) {
			if o.VariantID != candidate.VariantID {
				continue
			}
			for _, stored := range w.Offers {
				if stored.ID == o.ID && stored.StoreID != candidate.StoreID {
					stored.Price, stored.RegularPrice = o.Price, o.RegularPrice
					references = append(references, stored)
					sum.Add(sum, big.NewInt(offerBase(stored)))
					e.ReferenceCount++
				}
			}
		}
	}
	slices.SortFunc(references, func(a, b catalog.Offer) int { return strings.Compare(a.ID, b.ID) })
	e.ReferenceSum = sum.String()
	base := offerBase(candidate)
	if e.Controls.PriceToleranceBPS > 0 {
		if e.ReferenceCount == 0 {
			e.PriceReview = true
		} else {
			x := new(big.Int).Mul(big.NewInt(base), big.NewInt(e.ReferenceCount))
			x.Mul(x, big.NewInt(10000))
			low := new(big.Int).Mul(sum, big.NewInt(int64(10000-e.Controls.PriceToleranceBPS)))
			high := new(big.Int).Mul(sum, big.NewInt(int64(10000+e.Controls.PriceToleranceBPS)))
			e.PriceReview = x.Cmp(low) < 0 || x.Cmp(high) > 0
		}
	}
	if e.Controls.DiscountToleranceBPS > 0 && candidate.RegularPrice > candidate.Price {
		discount := new(big.Int).Mul(big.NewInt(candidate.RegularPrice-candidate.Price), big.NewInt(10000))
		limit := new(big.Int).Mul(big.NewInt(base), big.NewInt(int64(e.Controls.DiscountToleranceBPS)))
		e.DiscountReview = discount.Cmp(limit) > 0
	}
	e.Fingerprint = axisHash([]any{e.Controls, references, candidate})
	return e
}

func applyReviewedSellerOffer(w *Workspace, a identity.User, c Command, id string, now time.Time) error {
	// Validate the complete normal mutation first, including stock, method and category scope.
	copy := *w
	copy.Offers = slices.Clone(w.Offers)
	validated := c
	if c.Action == "offer.update" && c.Offer != nil && c.Offer.Price == nil && c.Offer.RegularPrice == nil {
		validated.Action = "offer.stock.update"
	}
	if err := applyProduct(&copy, validated, id); err != nil {
		return err
	}
	if c.Action == "offer.stock.update" || c.Offer == nil || c.Offer.Price == nil && c.Offer.RegularPrice == nil {
		w.Offers = copy.Offers
		return nil
	}
	offerID := c.Target
	if c.Action == "offer.create" {
		offerID = id
	}
	for i := range copy.Offers {
		candidate := copy.Offers[i]
		if candidate.ID != offerID {
			continue
		}
		e := evaluateSellerOffer(*w, candidate)
		previousPrice, previousRegular := int64(0), int64(0)
		for _, o := range w.Offers {
			if o.ID == offerID {
				previousPrice, previousRegular = o.Price, o.RegularPrice
			}
		}
		if c.Action != "offer.create" && candidate.Price == previousPrice && candidate.RegularPrice == previousRegular {
			w.Offers = copy.Offers
			return nil
		}
		for j := range w.OfferRevisions {
			r := &w.OfferRevisions[j]
			if r.OfferID == offerID && r.State == "pending" {
				r.State = "superseded"
				r.Version++
			}
		}
		revision := OfferRevision{ClearGold: c.Offer.Gold != nil && c.Offer.Gold.ProfileID == "", ID: id, OfferID: offerID, ProductID: candidate.ProductID, StoreID: candidate.StoreID, State: "applied", Price: candidate.Price, RegularPrice: candidate.RegularPrice, PreviousPrice: previousPrice, PreviousRegularPrice: previousRegular, BaseOfferVersion: candidate.Version, Version: 1, Evaluation: e, SubmittedBy: a.ID, SubmittedAt: now}
		if e.PriceReview || e.DiscountReview {
			copy.Offers[i].Price, copy.Offers[i].RegularPrice = previousPrice, previousRegular
			revision.State = "pending"
			enqueueBaleOfferOutliers(w, candidate, e, id, true, now)
		} else {
			revision.ApprovedEvaluation, revision.ReviewedBy, revision.ReviewedAt = &e, "system", &now
		}
		w.OfferRevisions = append(w.OfferRevisions, revision)
		w.Offers = copy.Offers
		return nil
	}
	return ErrNotFound
}

func applyOfferControl(w *Workspace, a identity.User, c Command, now time.Time, event *Audit) error {
	if c.Action == "settings.seller-offers.set" {
		in := c.SellerOfferControls
		if in == nil || in.PriceToleranceBPS < 0 || in.PriceToleranceBPS > 10000 || in.DiscountToleranceBPS < 0 || in.DiscountToleranceBPS > 10000 {
			return ErrInvalid
		}
		if c.Version != offerControls(*w).Version {
			return ErrConflict
		}
		next := *in
		next.Version = c.Version + 1
		previous := offerControls(*w)
		event.Before = map[string]string{"price_tolerance_bps": strconv.Itoa(previous.PriceToleranceBPS), "discount_tolerance_bps": strconv.Itoa(previous.DiscountToleranceBPS), "version": strconv.Itoa(previous.Version)}
		event.After = map[string]string{"price_tolerance_bps": strconv.Itoa(next.PriceToleranceBPS), "discount_tolerance_bps": strconv.Itoa(next.DiscountToleranceBPS), "version": strconv.Itoa(next.Version)}
		w.SellerOfferControls = &next
		return nil
	}
	for i := range w.OfferRevisions {
		r := &w.OfferRevisions[i]
		if r.ID != c.Target {
			continue
		}
		if r.Version != c.Version || r.State != "pending" {
			return ErrConflict
		}
		if strings.TrimSpace(c.Reason) == "" {
			return ErrInvalid
		}
		if c.Action == "offer.review.reject" {
			r.State = "rejected"
		} else {
			for j := range w.Offers {
				o := &w.Offers[j]
				if o.ID != r.OfferID {
					continue
				}
				if o.Version != r.BaseOfferVersion {
					return ErrConflict
				}
				product, err := findProduct(w, o.ProductID)
				if err != nil || goldPolicyFor(*w, product.CategoryID, o.StoreID).Mode == goldFormula || o.Gold != nil && !r.ClearGold {
					return ErrConflict
				}
				candidate := *o
				candidate.Price, candidate.RegularPrice = r.Price, r.RegularPrice
				e := evaluateSellerOffer(*w, candidate)
				if c.Value != e.Fingerprint {
					return ErrConflict
				}
				// Reuse mutation validation at approval; revoked store eligibility cannot be bypassed.
				check := *w
				check.Offers = slices.Clone(w.Offers)
				if err := applyProduct(&check, Command{Action: "offer.price.update", Target: o.ID, Version: o.Version, Offer: &OfferInput{Price: &r.Price, RegularPrice: &r.RegularPrice}}, ""); err != nil {
					return err
				}
				*o = check.Offers[j]
				if r.ClearGold {
					o.Gold = nil
				}
				r.ApprovedEvaluation = &e
				r.State = "approved"
				break
			}
			if r.State != "approved" {
				return ErrNotFound
			}
		}
		r.Reason, r.ReviewedBy, r.ReviewedAt = strings.TrimSpace(c.Reason), a.ID, &now
		r.Version++
		return nil
	}
	return ErrNotFound
}

func visibleOfferRevisions(w Workspace, a identity.User, productID string) []OfferRevision {
	out := []OfferRevision{}
	for _, r := range w.OfferRevisions {
		if productID != "" && r.ProductID != productID {
			continue
		}
		if a.Surface == identity.SurfaceSeller {
			if !canStore(w, a, r.StoreID, "read") && !canStore(w, a, r.StoreID, "price") {
				continue
			}
		} else if a.Role != identity.RoleSuperAdmin {
			continue
		}
		if w.Procurement != nil && (a.Surface == identity.SurfaceBackoffice || canStore(w, a, r.StoreID, "price")) {
			if n := w.Procurement.Pending[r.ID]; n > 0 {
				r.PurchaseCost = &n
			}
		}
		r.CurrentEvaluation = nil
		if r.State == "pending" {
			for _, o := range w.Offers {
				if o.ID == r.OfferID {
					r.Stale = o.Version != r.BaseOfferVersion
					if a.Surface == identity.SurfaceBackoffice {
						o.Price, o.RegularPrice = r.Price, r.RegularPrice
						e := evaluateSellerOffer(w, o)
						r.CurrentEvaluation = &e
					}
				}
			}
		}
		out = append(out, r)
	}
	return out
}
