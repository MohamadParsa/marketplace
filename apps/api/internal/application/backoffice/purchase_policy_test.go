package backoffice_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func policy(t *testing.T, h *commerceHarness, mode string, roles ...string) backoffice.PurchasePolicyView {
	t.Helper()
	ctx := context.Background()
	v, e := h.s.ReadPurchasePolicy(ctx, h.admin)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := h.s.SavePurchasePolicy(ctx, h.admin, commerce.PurchasePolicy{Version: v.Version, Mode: mode, Roles: roles, Message: "توقف آزمایشی خرید"}, h.key())
	return decodeCommerce[backoffice.PurchasePolicyView](t, raw, e)
}
func restricted(t *testing.T, e error) {
	t.Helper()
	var sales *backoffice.SalesRestrictionError
	if !errors.As(e, &sales) || sales.Message != "توقف آزمایشی خرید" {
		t.Fatal("expected restriction", e)
	}
}
func TestSalesClosedBlocksPlacementAndFundingButPreservesCart(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	cart := h.add(t, h.buyer, "offer1", 1)
	q := h.quote(t, h.buyer, "card-transfer")
	policy(t, h, "closed")
	before, _ := h.repo.Snapshot(ctx)
	_, e := h.s.AcceptQuote(ctx, h.buyer, backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman}, h.key())
	restricted(t, e)
	_, e = h.s.CreateDeposit(ctx, h.buyer, backoffice.DepositInput{MethodID: "card-transfer", AmountToman: "100000", Date: h.clock.Now().Format("2006-01-02"), Reference: "SALES-NEW"}, h.key())
	restricted(t, e)
	after, _ := h.repo.Snapshot(ctx)
	if !reflect.DeepEqual(before.Commerce.Carts, after.Commerce.Carts) || !reflect.DeepEqual(before.Offers, after.Offers) || len(after.Commerce.Purchases) != 0 || len(after.Commerce.Entries) != 0 {
		t.Fatal("restricted mutation wrote data")
	}
	prepared, e := h.s.PrepareCheckout(ctx, h.buyer)
	if e != nil || prepared.Cart.ID != cart.ID {
		t.Fatal("browsing/checkout data blocked", e)
	}
	policy(t, h, "open")
	p := h.accept(t, h.buyer, q)
	if p.ID == "" {
		t.Fatal("cart not resumable")
	}
}
func TestSalesGateDoesNotBlockReceivedFundsButStopsNewOrderDebit(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.add(t, h.other, "offer1", 1)
	p := h.accept(t, h.other, h.quote(t, h.other, "card-transfer"))
	d := h.deposit(t, h.other, p.ID, "card-transfer", "150000", "EXISTING-FUNDS")
	policy(t, h, "roles", "super-admin")
	h.approve(t, d)
	if h.wallet(t, h.other).BalanceToman != "150000" {
		t.Fatal("existing funding lost")
	}
	ps, _ := h.s.ReadPurchases(ctx, h.other, p.ID)
	_, e := h.s.ConfirmPurchase(ctx, h.admin, backoffice.PurchaseAdminInput{ID: p.ID, Version: ps[0].Version}, h.key())
	restricted(t, e)
	if h.wallet(t, h.other).BalanceToman != "150000" {
		t.Fatal("admin bypass debited blocked buyer")
	}
	policy(t, h, "open")
	raw, e := h.s.ConfirmPurchase(ctx, h.admin, backoffice.PurchaseAdminInput{ID: p.ID, Version: ps[0].Version}, h.key())
	paid := decodeCommerce[backoffice.PurchaseView](t, raw, e)
	policy(t, h, "closed")
	raw, e = h.s.ConfirmPurchase(ctx, h.admin, backoffice.PurchaseAdminInput{ID: p.ID, Version: paid.Version}, h.key())
	decodeCommerce[backoffice.PurchaseView](t, raw, e)
	if h.wallet(t, h.other).BalanceToman != "30000" {
		t.Fatal("paid replay changed debit")
	}
	if len(paid.OrderIDs) != 1 {
		t.Fatalf("expected one paid order, got %v", paid.OrderIDs)
	}
	if _, e := h.s.ReadOrderOperations(ctx, h.admin, paid.OrderIDs[0], ""); e != nil {
		t.Fatal("operations on the paid order are unavailable", e)
	}
}
func TestSalesRolesUseFreshGlobalAndStoreMembership(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	policy(t, h, "roles", "super-admin")
	if v, _ := h.s.ReadPurchaseAccess(ctx, h.buyer.ID); !v.Allowed {
		t.Fatal("admin role missing")
	}
	if v, _ := h.s.ReadPurchaseAccess(ctx, h.other.ID); v.Allowed {
		t.Fatal("wrong staff role allowed")
	}
	policy(t, h, "roles", "seller")
	h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: h.other.ID, StoreID: "store1"})
		return nil
	})
	if v, _ := h.s.ReadPurchaseAccess(ctx, h.other.ID); !v.Allowed {
		t.Fatal("seller missing")
	}
	h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.StoreMemberships = nil
		w.Access = &backoffice.AccessDirectory{Roles: []identity.RoleDefinition{{ID: "test-purchase", Name: "نقش آزمون", Scope: identity.ScopeGlobal}}, Grants: []identity.RoleGrant{{UserID: h.other.ID, RoleID: "test-purchase"}}}
		return nil
	})
	policy(t, h, "roles", "test-purchase")
	if v, _ := h.s.ReadPurchaseAccess(ctx, h.other.ID); !v.Allowed {
		t.Fatal("custom role missing")
	}
	h.repo.Update(ctx, func(w *backoffice.Workspace) error { w.Access.Grants = nil; return nil })
	if v, _ := h.s.ReadPurchaseAccess(ctx, h.other.ID); v.Allowed {
		t.Fatal("revoked role still allowed")
	}
	seller := h.admin
	seller.Surface = identity.SurfaceSeller
	if _, e := h.s.ReadPurchasePolicy(ctx, seller); e != backoffice.ErrForbidden {
		t.Fatal("seller surface controls global purchase policy")
	}
}
func TestSalesPolicyAndPlacementAreSerialized(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	h.add(t, h.buyer, "offer1", 1)
	q := h.quote(t, h.buyer, "card-transfer")
	var placement error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, placement = h.s.AcceptQuote(ctx, h.buyer, backoffice.AcceptQuoteInput{QuoteID: q.ID, AcceptedTotalToman: q.TotalToman}, "race-purchase")
	}()
	go func() {
		defer wg.Done()
		if _, e := h.s.SavePurchasePolicy(ctx, h.admin, commerce.PurchasePolicy{Mode: "closed", Message: "توقف آزمایشی خرید"}, "race-policy"); e != nil {
			t.Error(e)
		}
	}()
	wg.Wait()
	w, _ := h.repo.Snapshot(ctx)
	pi, si := -1, -1
	for i, op := range w.Commerce.Operations {
		if strings.HasPrefix(op.Scope, "purchase:") {
			pi = i
		}
		if strings.HasPrefix(op.Scope, "purchase-policy:") {
			si = i
		}
	}
	if placement == nil {
		if pi < 0 || si < pi {
			t.Fatal("purchase committed after closing")
		}
	} else {
		restricted(t, placement)
		if pi >= 0 {
			t.Fatal("blocked purchase recorded")
		}
	}
}
