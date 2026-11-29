package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestCouponStoreRestrictionAllocationTargetsAndRounding(t *testing.T) {
	for _, tc := range []struct{ target, kind, value, discount string }{
		{"items", "percent", "10", "20000"}, {"shipping", "percent", "10", "2000"}, {"order", "percent", "10", "22000"},
		{"items", "fixed", "500000", "200000"}, {"shipping", "fixed", "500000", "20000"}, {"order", "fixed", "500000", "220000"},
		{"order", "fixed", "0.1", "0.1"},
	} {
		t.Run(tc.target+tc.kind+tc.value, func(t *testing.T) {
			h := newCommerceHarness(t)
			ctx := context.Background()
			rule := couponDraft()
			rule.Target, rule.Kind, rule.Value = tc.target, tc.kind, tc.value
			rule.StoreIDs = []string{"store1"}
			rule.SaleMethodIDs = []string{"cash"}
			h.coupon(t, rule)
			h.add(t, h.buyer, "offer1", 2)
			h.add(t, h.buyer, "offer2", 1)
			in := h.v2Input(t, h.buyer)
			in.CouponCode = rule.Code
			q := h.v2Quote(t, h.buyer, in)
			if q.DiscountToman != tc.discount || q.CouponScopeNote == "" {
				t.Fatal(q)
			}
			w, _ := h.repo.Snapshot(ctx)
			usage := w.Commerce.Quotes[len(w.Commerce.Quotes)-1].Discount
			var sum commerce.Amount
			for _, a := range usage.Allocations {
				if a.StoreID != "store1" {
					t.Fatal("other store discounted", a)
				}
				if a.Platform+a.Seller != a.Amount {
					t.Fatal("funding split", a)
				}
				sum += a.Amount
			}
			if sum != usage.Amount {
				t.Fatal("allocation remainder lost")
			}
			in.CouponCode = ""
			all := h.v2Quote(t, h.buyer, in)
			if all.TotalToman != "360000" {
				t.Fatal(all.TotalToman)
			}
		})
	}
}

func couponSalesFixture(t *testing.T, h *commerceHarness) {
	t.Helper()
	if e := h.repo.Update(context.Background(), func(w *backoffice.Workspace) error {
		w.Sales = &commerce.SalesSettings{Version: 1, Methods: []commerce.SalesMethod{{ID: "cash", Name: "نقدی", Active: true, PaymentMethodIDs: []string{"card-transfer"}}, {ID: "installment", Name: "اقساطی آزمون", Active: true, MarkupBPS: 1000, PaymentMethodIDs: []string{"local"}}}}
		for i := range w.Commerce.Settings.Methods {
			if w.Commerce.Settings.Methods[i].ID == "local" {
				w.Commerce.Settings.Methods[i].GatewayProvider = "zarinpal"
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestCouponSalesPaymentGatewayORWithinAndAcrossDimensions(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		sales        []string
		payments     []commerce.CouponPaymentTarget
		want         error
	}{
		{"cash-ok", "card-transfer", []string{"cash"}, []commerce.CouponPaymentTarget{{Kind: "method", ID: "card-transfer"}}, nil},
		{"sale-mismatch", "local", []string{"cash"}, nil, backoffice.ErrCouponSale},
		{"method-mismatch", "local", nil, []commerce.CouponPaymentTarget{{Kind: "method", ID: "card-transfer"}}, backoffice.ErrCouponPayment},
		{"sales-or", "local", []string{"cash", "installment"}, nil, nil},
		{"payments-or", "local", nil, []commerce.CouponPaymentTarget{{Kind: "method", ID: "card-transfer"}, {Kind: "gateway", ID: "zarinpal"}}, nil},
		{"gateway-match", "local", []string{"installment"}, []commerce.CouponPaymentTarget{{Kind: "gateway", ID: "zarinpal"}}, nil},
		{"gateway-mismatch", "card-transfer", nil, []commerce.CouponPaymentTarget{{Kind: "gateway", ID: "zarinpal"}}, backoffice.ErrCouponPayment},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCommerceHarness(t)
			couponSalesFixture(t, h)
			rule := couponDraft()
			rule.SaleMethodIDs, rule.PaymentTargets, rule.StoreIDs = tc.sales, tc.payments, []string{"store1"}
			h.coupon(t, rule)
			h.add(t, h.buyer, "offer1", 1)
			in := h.v2Input(t, h.buyer)
			in.PaymentMethodID = tc.method
			in.CouponCode = rule.Code
			b, e := h.s.CreateQuote(context.Background(), h.buyer, in, h.key())
			if tc.want != nil {
				if !errors.Is(e, tc.want) {
					t.Fatal(e)
				}
				return
			}
			q := decodeCommerce[backoffice.QuoteView](t, b, e)
			want := "10000"
			if tc.method == "local" {
				want = "11000"
			}
			if q.DiscountToman != want {
				t.Fatal("markup excluded from eligible base", q)
			}
		})
	}
}

func TestCouponPaymentNeedsPositiveNewFundingAndActualVerifiedSource(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	rule := couponDraft()
	rule.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "method", ID: "card-transfer"}}
	saved := h.coupon(t, rule)
	// This old credit cannot qualify as payment for the current purchase.
	h.approve(t, h.deposit(t, h.buyer, "", "card-transfer", "200000", "44111001"))
	h.add(t, h.buyer, "offer1", 1)
	in := h.v2Input(t, h.buyer)
	in.CouponCode = rule.Code
	in.WalletToman = "110000"
	if _, e := h.s.CreateQuote(ctx, h.buyer, in, h.key()); !errors.Is(e, backoffice.ErrCouponPayment) {
		t.Fatal("wallet-only selected method qualified", e)
	}
	in.WalletToman = "10000"
	q := h.v2Quote(t, h.buyer, in)
	if q.FundingToman != "100000" {
		t.Fatal(q)
	}
	p := h.v2Accept(t, h.buyer, q)
	if _, e := h.s.ConfirmPurchase(ctx, h.finance, backoffice.PurchaseAdminInput{ID: p.ID, Version: p.Version}, h.key()); !errors.Is(e, backoffice.ErrCouponPayment) {
		t.Fatal("unfunded coupon posted", e)
	}
	// An unrelated top-up also cannot qualify, even though the wallet balance is sufficient.
	h.approve(t, h.deposit(t, h.buyer, "", "card-transfer", "100000", "44111002"))
	if _, e := h.s.ConfirmPurchase(ctx, h.finance, backoffice.PurchaseAdminInput{ID: p.ID, Version: p.Version}, h.key()); !errors.Is(e, backoffice.ErrCouponPayment) {
		t.Fatal("unallocated old top-up qualified", e)
	}
	d := h.approve(t, h.deposit(t, h.buyer, p.ID, "card-transfer", q.FundingToman, "44111003"))
	b, e := h.s.ConfirmPurchase(ctx, h.finance, backoffice.PurchaseAdminInput{ID: p.ID, Version: p.Version}, h.key())
	p = decodeCommerce[backoffice.PurchaseView](t, b, e)
	if p.Status != "confirmed" {
		t.Fatal(p)
	}
	w, _ := h.repo.Snapshot(ctx)
	snap := w.Commerce.Quotes[len(w.Commerce.Quotes)-1]
	if len(snap.Discount.PaymentEvidence) != 1 || snap.Discount.PaymentEvidence[0].DepositID != d.ID || snap.Discount.PaymentEvidence[0].Amount != 1000000 {
		t.Fatal("missing actual source snapshot", snap.Discount)
	}
	// Changing the coupon affects future quotes only, not the paid order's restriction/source snapshot.
	rule = saved.CouponInput
	rule.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "method", ID: "local"}}
	h.coupon(t, rule)
	after, _ := h.repo.Snapshot(ctx)
	old := after.Commerce.Quotes[len(after.Commerce.Quotes)-1]
	if old.Discount.Coupon.PaymentTargets[0].ID != "card-transfer" || old.Discount.PaymentEvidence[0].DepositID != d.ID {
		t.Fatal("paid coupon snapshot rewritten")
	}
}

func TestCouponNoArtificialPaymentForZeroTotalAndChangedConditions(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	rule := couponDraft()
	rule.Target = "order"
	rule.Kind = "fixed"
	rule.Value = "500000"
	rule.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "method", ID: "card-transfer"}}
	saved := h.coupon(t, rule)
	h.add(t, h.buyer, "offer1", 1)
	in := h.v2Input(t, h.buyer)
	in.CouponCode = rule.Code
	if _, e := h.s.CreateQuote(ctx, h.buyer, in, h.key()); !errors.Is(e, backoffice.ErrCouponPayment) {
		t.Fatal("zero became synthetic payment", e)
	}
	rule = saved.CouponInput
	rule.Kind = "percent"
	rule.Value = "10"
	saved = h.coupon(t, rule)
	q := h.v2Quote(t, h.buyer, in)
	rule = saved.CouponInput
	rule.StoreIDs = []string{"store2"}
	h.coupon(t, rule)
	if _, e := h.s.AcceptQuote(ctx, h.buyer, backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman, TermsDigest: q.TermsDigest}, h.key()); !errors.Is(e, backoffice.ErrCouponStore) {
		t.Fatal("changed rule accepted", e)
	}
	dir, _ := h.s.ReadCoupons(ctx, h.admin)
	if dir.Items[0].Consumed != 0 || dir.Items[0].Reserved != 0 {
		t.Fatal("failed eligibility consumed quota")
	}
}

func TestCouponRestrictionsValidationPreviewAndSellerDenial(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	couponSalesFixture(t, h)
	for _, edit := range []func(*backoffice.CouponInput){
		func(c *backoffice.CouponInput) { c.SaleMethodIDs = []string{"missing"} },
		func(c *backoffice.CouponInput) { c.StoreIDs = []string{"missing"} },
		func(c *backoffice.CouponInput) { c.StoreIDs = []string{"store1", "store1"} },
		func(c *backoffice.CouponInput) {
			c.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "gateway", ID: "made-up"}}
		},
		func(c *backoffice.CouponInput) {
			c.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "method", ID: "card-transfer"}, {Kind: "method", ID: "card-transfer"}}
		},
		func(c *backoffice.CouponInput) {
			c.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "token", ID: "card-transfer"}}
		},
	} {
		bad := couponDraft()
		edit(&bad)
		if _, e := h.s.SaveCoupon(ctx, h.admin, bad, h.key()); !errors.Is(e, backoffice.ErrInvalid) {
			t.Fatal("unknown/duplicate typed restriction", e)
		}
	}
	rule := couponDraft()
	rule.SaleMethodIDs = []string{"installment"}
	rule.PaymentTargets = []commerce.CouponPaymentTarget{{Kind: "gateway", ID: "zarinpal"}}
	rule.StoreIDs = []string{"store1"}
	saved := h.coupon(t, rule)
	preview, e := h.s.PreviewCoupon(ctx, h.admin, backoffice.CouponPreviewInput{CouponID: saved.ID, OfferID: "offer1", Quantity: 1, ShippingToman: "20000", PaymentMethodID: "local", WalletToman: "10000"})
	if e != nil {
		t.Fatal(e)
	}
	if preview["discount_toman"] != "11000" || preview["subtotal_toman"] != "110000" {
		t.Fatal(preview)
	}
	if _, e := h.s.PreviewCoupon(ctx, h.admin, backoffice.CouponPreviewInput{CouponID: saved.ID, OfferID: "offer1", Quantity: 1, ShippingToman: "20000", PaymentMethodID: "local", WalletToman: "119000"}); !errors.Is(e, backoffice.ErrCouponPayment) {
		t.Fatal(e)
	}
	dir, _ := h.s.ReadCoupons(ctx, h.admin)
	if dir.Items[0].Reserved != 0 || dir.Items[0].Consumed != 0 || len(dir.Choices.Payments) < 2 {
		t.Fatal(dir)
	}
	seller := identity.User{ID: h.admin.ID, Role: identity.RoleSuperAdmin, Active: true, Surface: identity.SurfaceSeller}
	if _, e := h.s.SaveCoupon(ctx, seller, rule, h.key()); !errors.Is(e, backoffice.ErrForbidden) {
		t.Fatal("seller self granted coupon", e)
	}
	if _, e := h.s.ActivateCoupon(ctx, seller, backoffice.CouponActivationInput{ID: saved.ID, Version: 1, Active: false}, h.key()); !errors.Is(e, backoffice.ErrForbidden) {
		t.Fatal("seller changed coupon", e)
	}
}

func TestCouponScopedRefundKeepsOtherStoreAmountQuotaAndCreditRestrictions(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	rule := couponDraft()
	rule.StoreIDs = []string{"store1"}
	h.coupon(t, rule)
	h.credit(t, "250000", false)
	h.add(t, h.buyer, "offer1", 1)
	h.add(t, h.buyer, "offer2", 1)
	in := h.v2Input(t, h.buyer)
	in.CouponCode = rule.Code
	in.WalletToman = "250000"
	in.PaymentMethodID = ""
	q := h.v2Quote(t, h.buyer, in)
	if q.TotalToman != "250000" {
		t.Fatal(q)
	}
	p := h.v2Accept(t, h.buyer, q)
	w, _ := h.repo.Snapshot(ctx)
	// Shipping returns only once the whole purchase is cancelled, preserving the existing policy.
	for _, tc := range []struct{ store, expected string }{{"store2", "120000"}, {"store1", "130000"}} {
		index := -1
		for i, id := range p.OrderIDs {
			for _, o := range w.Orders {
				if o.ID == id && o.StoreID == tc.store {
					index = i
				}
			}
		}
		if index < 0 {
			t.Fatal("store order missing")
		}
		r := createCase(t, h, p, "cancel", index, 1)
		r = reviewCase(t, h, r, "approve", nil)
		refund := caseRefundInput(t, h, p, r, "wallet")
		if refund.AcceptedAmountToman != tc.expected {
			t.Fatal("scoped net refund", tc, refund.AcceptedAmountToman)
		}
		b, e := h.s.RefundOrderRequest(ctx, h.finance, refund, h.key())
		decodeCommerce[backoffice.OrderRefundSummary](t, b, e)
	}
	after, _ := h.repo.Snapshot(ctx)
	for _, lot := range after.Commerce.CreditLots {
		if lot.UserID == h.buyer.ID && lot.Amount-lot.Spent > 0 && lot.CanWithdraw() {
			t.Fatal("restricted refund became withdrawable")
		}
	}
	dir, e := h.s.ReadCoupons(ctx, h.admin)
	if e != nil || dir.Items[0].Consumed != 1 {
		t.Fatal("refund returned coupon usage", dir, e)
	}
}
