package backoffice_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func setWithdrawal(t *testing.T, h *commerceHarness, level, id, value string) {
	t.Helper()
	w, _ := h.repo.Snapshot(context.Background())
	version := 0
	switch level {
	case "category":
		for _, c := range w.Categories {
			if c.ID == id {
				version = c.Version
			}
		}
	case "product":
		for _, p := range w.Products {
			if p.ID == id {
				version = p.Version
			}
		}
	case "variant":
		for _, v := range w.Variants {
			if v.ID == id {
				version = v.Version
			}
		}
	}
	if e := h.s.Execute(context.Background(), h.admin, backoffice.Command{Action: backoffice.CancellationPolicyWrite, PolicyLevel: level, Target: id, Value: value, Version: version, IdempotencyKey: h.key()}); e != nil {
		t.Fatal(e)
	}
}

func TestCancellationPolicySnapshotMixedOrderAndSupportExceptions(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		p := w.Products[0]
		p.ID = "unrestricted-phone"
		w.Products = append(w.Products, p)
		w.Variants = append(w.Variants, catalog.Variant{ID: "unrestricted-v", ProductID: p.ID, Version: 1})
		w.Offers[1].ProductID = p.ID
		w.Offers[1].VariantID = "unrestricted-v"
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	w, _ := h.repo.Snapshot(ctx)
	one := w.Offers[0]
	setWithdrawal(t, h, "variant", one.VariantID, "on")
	detail, e := backoffice.BuildProductDetail(func() backoffice.Workspace { w, _ := h.repo.Snapshot(ctx); return w }(), one.ProductID, one.VariantID, one.ID)
	if e != nil || !detail.Offers[0].Cancellation.RestrictsWithdrawal() {
		t.Fatal("PDP policy", e)
	}
	h.add(t, h.buyer, "offer1", 1)
	h.add(t, h.buyer, "offer2", 1)
	cart, e := h.s.ReadCart(ctx, backoffice.CartOwner{Actor: h.buyer})
	if e != nil || !cart.Items[0].Cancellation.RestrictsWithdrawal() {
		t.Fatal("cart policy", e)
	}
	q := h.quote(t, h.buyer, "local")
	if !q.Lines[0].Cancellation.RestrictsWithdrawal() {
		t.Fatal("quote policy missing")
	}
	p := h.accept(t, h.buyer, q)
	setWithdrawal(t, h, "variant", one.VariantID, "off")
	if _, e = h.s.CancelPurchase(ctx, h.buyer, p.ID, "انصراف اختیاری", h.key()); !errors.Is(e, backoffice.ErrCancellationRestricted) {
		t.Fatal("unpaid cancellation bypassed snapshot", e)
	}
	d := h.deposit(t, h.buyer, p.ID, "local", q.TotalToman, "cancellation-funding")
	h.approve(t, d)
	b, e := h.s.ConfirmPurchase(ctx, h.admin, backoffice.PurchaseAdminInput{ID: p.ID, Version: p.Version}, h.key())
	p = decodeCommerce[backoffice.PurchaseView](t, b, e)
	dir, e := h.s.ReadOrderRequests(ctx, h.buyer, p.ID)
	if e != nil || !dir.Items[0].WithdrawalRestricted || dir.Items[0].AvailableCancel != 0 {
		t.Fatal("customer eligibility", dir, e)
	}
	locked := dir.Items[0]
	in := backoffice.OrderRequestInput{PurchaseID: p.ID, Version: dir.Version, Kind: "cancel", Reason: "درخواست ساختگی", Items: []backoffice.RequestedItemInput{{OrderID: locked.OrderID, ItemID: locked.ItemID, Quantity: 1}}}
	if _, e = h.s.CreateOrderRequest(ctx, h.buyer, in, h.key()); !errors.Is(e, backoffice.ErrCancellationRestricted) {
		t.Fatal("direct cancellation bypass", e)
	}
	if _, e = h.s.CancelPurchase(ctx, h.buyer, p.ID, "درخواست کلی ساختگی", h.key()); !errors.Is(e, backoffice.ErrCancellationRestricted) {
		t.Fatal("legacy route bypass", e)
	}
	// Unrestricted sibling remains available; a rejected request releases its units.
	r := createCase(t, h, p, "cancel", 1, 1)
	reviewCase(t, h, r, "reject", nil)
	dir, _ = h.s.ReadOrderRequests(ctx, h.admin, p.ID)
	in.Version = dir.Version
	b, e = h.s.CreateOrderRequest(ctx, h.admin, in, h.key())
	r = decodeCommerce[backoffice.OrderRequestView](t, b, e)
	reviewCase(t, h, r, "reject", nil)
	// Support can handle supply failure; shipping/return follows the existing independent process.
	if e = h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Settings.Shipping[0].DispatchIdentifier = "tracking"
		for i := range w.Orders {
			w.Orders[i].ShippingTerms.DispatchIdentifier = "tracking"
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	for _, action := range []string{"start", "supply", "pack", "ship", "deliver"} {
		operationStep(t, h, h.admin, p.OrderIDs[0], action)
	}
	r = createCase(t, h, p, "return", 0, 1)
	if r.Kind != "return" {
		t.Fatal("return blocked")
	}
	w, _ = h.repo.Snapshot(ctx)
	if !w.Orders[0].Items[0].Cancellation.RestrictsWithdrawal() || len(w.Commerce.Entries) != 2 {
		t.Fatal("snapshot overwritten or request changed money")
	}
}

func TestCancellationPolicyChangeBeforePlaceRequiresReviewAndOldOrderUnrestricted(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.add(t, h.buyer, "offer1", 1)
	q := h.quote(t, h.buyer, "local")
	w, _ := h.repo.Snapshot(ctx)
	setWithdrawal(t, h, "variant", w.Offers[0].VariantID, "on")
	if _, e := h.s.AcceptQuote(ctx, h.buyer, backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman}, h.key()); !errors.Is(e, backoffice.ErrCheckoutChanged) {
		t.Fatal("changed policy accepted", e)
	}
	// Existing persisted purchases lacking a snapshot must never derive restrictions from today's catalog.
	h2, p := paidOperationsHarness(t)
	if e := h2.repo.Update(ctx, func(w *backoffice.Workspace) error {
		on := true
		for i := range w.Variants {
			w.Variants[i].WithdrawalBlocked = &on
		}
		for i := range w.Orders {
			for j := range w.Orders[i].Items {
				w.Orders[i].Items[j].Cancellation = nil
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	r := createCase(t, h2, p, "cancel", 0, 1)
	if r.Status != "requested" {
		t.Fatal(r)
	}
}

func TestCancellationPolicyCommandAccessVersionAndAudit(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	w, _ := h.repo.Snapshot(ctx)
	v := w.Variants[0]
	in := backoffice.Command{Action: backoffice.CancellationPolicyWrite, PolicyLevel: "variant", Target: v.ID, Value: "on", Version: v.Version, IdempotencyKey: h.key()}
	seller := h.admin
	seller.Surface = identity.SurfaceSeller
	if e := h.s.Execute(ctx, seller, in); e != backoffice.ErrForbidden {
		t.Fatal("seller altered shared policy", e)
	}
	if e := h.s.Execute(ctx, h.buyer, in); e != backoffice.ErrForbidden {
		t.Fatal(e)
	}
	bad := in
	bad.Value = "surprise"
	if e := h.s.Execute(ctx, h.admin, bad); e != backoffice.ErrInvalid {
		t.Fatal(e)
	}
	if e := h.s.Execute(ctx, h.admin, in); e != nil {
		t.Fatal(e)
	}
	if e := h.s.Execute(ctx, h.admin, in); e != nil {
		t.Fatal("idempotent set", e)
	}
	in.IdempotencyKey = h.key()
	if e := h.s.Execute(ctx, h.admin, in); e != backoffice.ErrConflict {
		t.Fatal("stale write", e)
	}
	w, _ = h.repo.Snapshot(ctx)
	audit := w.Audit[len(w.Audit)-1]
	if audit.Before["policy"] != "inherit" || audit.After["policy"] != "on" {
		t.Fatal(audit)
	}
}

func TestRenewedPurchaseKeepsAcceptedCancellationPolicy(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	w, _ := h.repo.Snapshot(ctx)
	id := w.Variants[0].ID
	setWithdrawal(t, h, "variant", id, "on")
	h.add(t, h.buyer, "offer1", 1)
	q := h.quote(t, h.buyer, "local")
	p := h.accept(t, h.buyer, q)
	setWithdrawal(t, h, "variant", id, "off")
	h.clock.now = h.clock.now.Add(31 * time.Minute)
	if e := h.s.ReleaseExpiredCommerce(ctx); e != nil {
		t.Fatal(e)
	}
	b, e := h.s.CreateQuote(ctx, h.buyer, backoffice.QuoteInput{PurchaseID: p.ID, AddressID: q.Address.ID, Shipping: map[string]string{"store1": "post"}, PaymentMethodID: "local"}, h.key())
	renewed := decodeCommerce[backoffice.QuoteView](t, b, e)
	if !renewed.Lines[0].Cancellation.RestrictsWithdrawal() || renewed.Lines[0].Cancellation.SourceVersion != q.Lines[0].Cancellation.SourceVersion {
		t.Fatal("renewal replaced accepted policy", renewed.Lines)
	}
}
