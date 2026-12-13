package backoffice_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func returnTestPurchase(t *testing.T, h *commerceHarness, first, second int) backoffice.PurchaseView {
	t.Helper()
	ctx := context.Background()
	h.add(t, h.buyer, "offer1", first)
	h.add(t, h.buyer, "offer2", second)
	q := h.quote(t, h.buyer, "local")
	p := h.accept(t, h.buyer, q)
	h.approve(t, h.deposit(t, h.buyer, p.ID, "local", q.TotalToman, "return-funded"))
	b, err := h.s.ConfirmPurchase(ctx, h.admin, backoffice.PurchaseAdminInput{ID: p.ID, Version: p.Version}, h.key())
	p = decodeCommerce[backoffice.PurchaseView](t, b, err)
	for _, id := range p.OrderIDs {
		for _, action := range []string{"start", "supply", "pack", "ship", "deliver"} {
			operationStep(t, h, h.admin, id, action)
		}
	}
	return p
}

func openItemsReturn(t *testing.T, h *commerceHarness, p backoffice.PurchaseView, quantities ...int) backoffice.OrderRequestView {
	t.Helper()
	ctx := context.Background()
	d, err := h.s.ReadOrderRequests(ctx, h.buyer, p.Number)
	if err != nil {
		t.Fatal(err)
	}
	items := []backoffice.RequestedItemInput{}
	for i, n := range quantities {
		if n > 0 {
			items = append(items, backoffice.RequestedItemInput{OrderID: d.Items[i].OrderID, ItemID: d.Items[i].ItemID, Quantity: n, Reason: "خرابی قلم آزمایشی"})
		}
	}
	b, err := h.s.CreateOrderRequest(ctx, h.admin, backoffice.OrderRequestInput{PurchaseID: p.ID, Version: d.Version, Kind: "return", Reason: "تماس ساختگی", Items: items}, h.key())
	return reviewCase(t, h, decodeCommerce[backoffice.OrderRequestView](t, b, err), "approve", nil)
}

func itemReturnStep(t *testing.T, h *commerceHarness, actor identity.User, r backoffice.OrderRequestView, line int, input backoffice.ReturnItemInput) backoffice.OrderRequestView {
	t.Helper()
	item := r.Items[line]
	input.RequestID, input.Version, input.OrderID, input.ItemID, input.Reason = r.ID, r.Version, item.OrderID, item.ItemID, "شرح آزمون"
	b, err := h.s.ProcessReturnItem(context.Background(), actor, input, h.key())
	return decodeCommerce[backoffice.OrderRequestView](t, b, err)
}

func TestItemReturnsPartialReceiptRefundAndNoChargeReplacement(t *testing.T) {
	h := newCommerceHarness(t)
	p := returnTestPurchase(t, h, 2, 1)
	ctx := context.Background()
	r := openItemsReturn(t, h, p, 2, 1)
	for i := range r.Items {
		r = itemReturnStep(t, h, h.admin, r, i, backoffice.ReturnItemInput{Action: "assign", Destination: "cherriva", ReturnShippingPayer: "seller", ReplacementShippingPayer: "cherriva"})
	}
	line := r.Items[0]
	tryRefund := func(qty int, key string) ([]byte, error) {
		return h.s.RefundOrderRequest(ctx, h.finance, backoffice.OrderRefundInput{ID: r.ID, Version: r.Version, OrderID: line.OrderID, ItemID: line.ItemID, Quantity: qty, Method: "wallet", AcceptedAmountToman: "100000", Reason: "تأیید آزمون"}, key)
	}
	if _, err := tryRefund(1, h.key()); err != backoffice.ErrConflict {
		t.Fatal("refunded before intake", err)
	}
	r = itemReturnStep(t, h, h.admin, r, 0, backoffice.ReturnItemInput{Action: "receive", Quantity: 1})
	if _, err := tryRefund(1, h.key()); err != backoffice.ErrConflict {
		t.Fatal("refunded before inspection", err)
	}
	r = itemReturnStep(t, h, h.admin, r, 0, backoffice.ReturnItemInput{Action: "inspect", Condition: "defective", Quantity: 1})
	if _, err := tryRefund(2, h.key()); err != backoffice.ErrConflict {
		t.Fatal("refunded missing unit", err)
	}
	b, err := tryRefund(1, "partial-refund")
	f := decodeCommerce[backoffice.OrderRefundSummary](t, b, err)
	again, err := tryRefund(1, "partial-refund")
	if err != nil || !bytes.Equal(b, again) || f.AmountToman != "100000" || f.ShippingToman != "0" {
		t.Fatal("wrong refund or duplicate", f, err)
	}

	d, err := h.s.ReadOrderRequests(ctx, h.admin, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	r = d.Requests[0]
	r = itemReturnStep(t, h, h.admin, r, 1, backoffice.ReturnItemInput{Action: "receive", Quantity: 1})
	r = itemReturnStep(t, h, h.admin, r, 1, backoffice.ReturnItemInput{Action: "inspect", Condition: "defective", Quantity: 1})
	r = itemReturnStep(t, h, h.admin, r, 1, backoffice.ReturnItemInput{Action: "replace", OfferID: "offer2", Quantity: 1})
	replacement := r.Items[1].Return.Units[0].ReplacementNumber
	if replacement == "" || r.Items[0].Return.Units[1].Received {
		t.Fatal("unexpected linkage or receipt", r)
	}
	view, err := h.s.ReadPurchases(ctx, h.buyer, replacement)
	if err != nil || len(view) != 1 || view[0].Quote.TotalToman != "0" || view[0].ReplacementFor != p.Number {
		t.Fatal("replacement payable or leaks", view, err)
	}
	for _, action := range []string{"start", "supply", "pack", "ship"} {
		operationStep(t, h, h.admin, view[0].OrderIDs[0], action)
	}
	after, err := h.s.ReadOrderRequests(ctx, h.buyer, p.ID)
	if err != nil || after.Requests[0].Items[1].Return.Units[0].DispatchReference == "" {
		t.Fatal("replacement tracking missing", after, err)
	}
	state, _ := h.repo.Snapshot(ctx)
	if len(state.Commerce.OrderRefunds) != 1 || state.Offers[0].Stock != 3 || state.Offers[1].Stock != 3 {
		t.Fatal("wrong inventory or refund count", state.Offers, state.Commerce.OrderRefunds)
	}
	if got := backoffice.BuildCatalogSales(state).Counts(h.clock.Now())["phone"]; got != 2 {
		t.Fatal("replacement counted as sale or refund counted twice", got)
	}
	report, err := h.s.ReadReturnFinance(ctx, h.finance, p.Number, 0, 50)
	if err != nil || report.Total != 2 {
		t.Fatal("finance rows missing", report, err)
	}
	if _, err = h.s.ReadReturnFinance(ctx, h.buyer, p.Number, 0, 50); err != backoffice.ErrForbidden {
		t.Fatal("finance report disclosed", err)
	}
}

func TestReturnSellerRoutingLimitsActionsToAssignedOwnItems(t *testing.T) {
	h := newCommerceHarness(t)
	p := returnTestPurchase(t, h, 2, 1)
	ctx := context.Background()
	err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: h.ops.ID, StoreID: "store1"})
		w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{ID: "test-returns-operator", Scope: identity.ScopeStore, Permissions: []string{"orders.read", backoffice.OrdersOperate}})
		w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: h.ops.ID, StoreID: "store1", RoleID: "test-returns-operator"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seller := h.ops
	seller.Surface = identity.SurfaceSeller
	r := openItemsReturn(t, h, p, 2, 1)
	for i := range r.Items {
		r = itemReturnStep(t, h, h.admin, r, i, backoffice.ReturnItemInput{Action: "assign", Destination: "seller", ReturnShippingPayer: "seller", ReplacementShippingPayer: "seller"})
	}
	foreign := r.Items[1]
	raw, err := h.s.ProcessReturnItem(ctx, seller, backoffice.ReturnItemInput{RequestID: r.ID, Version: r.Version, OrderID: foreign.OrderID, ItemID: foreign.ItemID, Action: "receive", Quantity: 1, Reason: "آزمون"}, h.key())
	if err != backoffice.ErrNotFound || len(raw) != 0 {
		t.Fatal("foreign seller operation", err)
	}
	d, err := h.s.ReadOrderRequests(ctx, seller, p.Number)
	if err != nil || len(d.Requests[0].Items) != 1 {
		t.Fatal("foreign seller data", d, err)
	}
	r = d.Requests[0]
	r = itemReturnStep(t, h, seller, r, 0, backoffice.ReturnItemInput{Action: "receive", Quantity: 2})
	r = itemReturnStep(t, h, seller, r, 0, backoffice.ReturnItemInput{Action: "inspect", Condition: "defective", Quantity: 2})
	before, _ := h.repo.Snapshot(ctx)
	r = itemReturnStep(t, h, seller, r, 0, backoffice.ReturnItemInput{Action: "seller-refund", Quantity: 1, Reference: "SELLER-REF-01", PaidDate: "2026-11-22", AmountToman: "100000"})
	r = itemReturnStep(t, h, seller, r, 0, backoffice.ReturnItemInput{Action: "seller-replace", Quantity: 1, Reference: "SELLER-TRACK-01"})
	if r.Items[0].Return.Units[0].RefundStatus != "bank-completed" || r.Items[0].Return.Units[1].DispatchReference != "SELLER-TRACK-01" {
		t.Fatal("external payment or dispatch not saved", r)
	}
	state, _ := h.repo.Snapshot(ctx)
	if len(state.Commerce.Purchases) != 1 || len(state.Commerce.OrderRefunds) != 1 || len(state.Commerce.Entries) != len(before.Commerce.Entries) || len(state.Commerce.Refunds) != len(before.Commerce.Refunds) {
		t.Fatal("seller-paid refund created a platform payment or sale")
	}
	finance, err := h.s.ReadReturnFinance(ctx, h.finance, p.Number, 0, 50)
	if err != nil || finance.Total != 2 {
		t.Fatal("seller actions missing from reconciliation", finance, err)
	}
}
