package backoffice

import (
	"errors"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

var ErrCouponPayment = errors.New("coupon_payment_mismatch")
var ErrCouponSale = errors.New("coupon_sale_mismatch")
var ErrCouponStore = errors.New("coupon_store_mismatch")

type CouponChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"`
}
type CouponChoices struct {
	Sales    []CouponChoice `json:"sales"`
	Payments []CouponChoice `json:"payments"`
	Stores   []CouponChoice `json:"stores"`
}

func couponChoices(w Workspace) CouponChoices {
	out := CouponChoices{Sales: []CouponChoice{}, Payments: []CouponChoice{}, Stores: []CouponChoice{}}
	for _, m := range salesSettings(w).Methods {
		out.Sales = append(out.Sales, CouponChoice{ID: m.ID, Name: m.Name})
	}
	for _, m := range commerceState(&w).Settings.Methods {
		if m.Kind != "wallet" {
			out.Payments = append(out.Payments, CouponChoice{ID: m.ID, Name: m.Name, Kind: "method"})
		}
	}
	for _, g := range GatewayProviders() {
		name := g.Name
		if !g.ExecutionReady {
			name += " (اتصال پرداخت هنوز فعال نشده)"
		}
		out.Payments = append(out.Payments, CouponChoice{ID: g.ID, Name: name, Kind: "gateway"})
	}
	for _, s := range w.Stores {
		out.Stores = append(out.Stores, CouponChoice{ID: s.ID, Name: s.Name})
	}
	return out
}
func validateCouponRestrictions(w Workspace, c commerce.Coupon) error {
	choices := couponChoices(w)
	valid := func(ids []string, options []CouponChoice) bool {
		if len(ids) > 2000 {
			return false
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] || !slices.ContainsFunc(options, func(o CouponChoice) bool { return o.ID == id }) {
				return false
			}
			seen[id] = true
		}
		return true
	}
	if !valid(c.SaleMethodIDs, choices.Sales) || !valid(c.StoreIDs, choices.Stores) || len(c.PaymentTargets) > 100 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, p := range c.PaymentTargets {
		key := p.Kind + ":" + p.ID
		if seen[key] || !slices.ContainsFunc(choices.Payments, func(o CouponChoice) bool { return o.ID == p.ID && o.Kind == p.Kind }) {
			return ErrInvalid
		}
		seen[key] = true
	}
	return nil
}
func couponMethodMatches(c commerce.Coupon, m commerce.PaymentMethod) bool {
	if len(c.PaymentTargets) == 0 {
		return true
	}
	for _, p := range c.PaymentTargets {
		if p.Kind == "method" && p.ID == m.ID || p.Kind == "gateway" && m.GatewayProvider != "" && p.ID == m.GatewayProvider {
			return true
		}
	}
	return false
}
func couponContextEligible(c commerce.Coupon, q commerce.Quote) error {
	saleID := "cash"
	if q.SalesMethod != nil {
		saleID = q.SalesMethod.ID
	}
	if len(c.SaleMethodIDs) > 0 && !slices.Contains(c.SaleMethodIDs, saleID) {
		return errors.Join(ErrCoupon, ErrCouponSale)
	}
	if !couponMethodMatches(c, q.PaymentMethod) {
		return errors.Join(ErrCoupon, ErrCouponPayment)
	}
	return nil
}
func couponFundingIntent(q commerce.Quote) error {
	if q.Discount == nil || len(q.Discount.Coupon.PaymentTargets) == 0 {
		return nil
	}
	selected := commerce.Amount(0)
	if q.Credit != nil {
		selected = q.Credit.Requested
	}
	if q.Total-selected <= 0 {
		return errors.Join(ErrCoupon, ErrCouponPayment)
	}
	return nil
}

// Only a verified deposit allocated to this purchase's new funding qualifies.
// Old wallet credits, an unallocated top-up and a selected method alone cannot qualify.
func finalizeCouponFunding(c *commerce.State, q *commerce.Quote) error {
	if q.Discount == nil || len(q.Discount.Coupon.PaymentTargets) == 0 {
		return nil
	}
	if q.Credit == nil || couponFundingIntent(*q) != nil {
		return errors.Join(ErrCoupon, ErrCouponPayment)
	}
	evidence := []commerce.CouponPaymentEvidence{}
	for _, a := range q.Credit.Funding {
		if a.Amount <= 0 {
			continue
		}
		for _, attempt := range c.PaymentAttempts {
			if a.LotID == attempt.ID+":credit" && attempt.QuoteID == q.ID && attempt.PurchaseID == q.PurchaseID &&
				attempt.Gateway != nil && attempt.Gateway.VerifiedAt != nil && attempt.Gateway.Provider == q.PaymentMethod.GatewayProvider && couponMethodMatches(q.Discount.Coupon, q.PaymentMethod) {
				evidence = append(evidence, commerce.CouponPaymentEvidence{AttemptID: attempt.ID, MethodID: q.PaymentMethod.ID, GatewayProvider: attempt.Gateway.Provider, Amount: a.Amount})
			}
		}
		for _, lot := range c.CreditLots {
			if lot.ID != a.LotID || lot.UserID != q.UserID || !strings.HasPrefix(lot.Source, "deposit:") {
				continue
			}
			depositID := strings.TrimPrefix(lot.Source, "deposit:")
			for _, d := range c.Deposits {
				if d.ID == depositID && d.PurchaseID == q.PurchaseID && d.UserID == q.UserID && d.Status == "approved" && d.Method.ID == q.PaymentMethod.ID && couponMethodMatches(q.Discount.Coupon, d.Method) {
					evidence = append(evidence, commerce.CouponPaymentEvidence{DepositID: d.ID, MethodID: d.Method.ID, GatewayProvider: d.Method.GatewayProvider, Amount: a.Amount})
				}
			}
		}
	}
	if len(evidence) == 0 {
		return errors.Join(ErrCoupon, ErrCouponPayment)
	}
	q.Discount.PaymentEvidence = evidence
	return nil
}
func requireCouponAdmin(w Workspace, a identity.User, permission string) error {
	if e := requireCommerceAdmin(w, a, permission); e != nil {
		return e
	}
	current, e := currentActor(w, a)
	if e != nil || current.Role != identity.RoleSuperAdmin {
		return ErrForbidden
	}
	return nil
}
