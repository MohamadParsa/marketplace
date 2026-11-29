package backoffice_test

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestSellerDeliveryIndependentGrantValidationRevocationAndAudit(t *testing.T) {
	h, p := paidOperationsHarness(t)
	ctx := context.Background()
	one, two := p.OrderIDs[0], p.OrderIDs[1]
	for _, id := range p.OrderIDs {
		for _, action := range []string{"start", "supply", "pack", "ship"} {
			operationStep(t, h, h.admin, id, action)
		}
	}
	seller := h.ops
	seller.Surface = identity.SurfaceSeller
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: seller.ID, StoreID: "store1"}, identity.StoreMembership{UserID: seller.ID, StoreID: "store2"})
		w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{ID: "read-operate", Scope: identity.ScopeStore, Permissions: []string{"orders.read", backoffice.OrdersOperate}})
		for _, store := range []string{"store1", "store2"} {
			w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: seller.ID, StoreID: store, RoleID: "read-operate"})
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	v, e := h.s.ReadOrderOperations(ctx, seller, one, "")
	if e != nil || slices.Contains(v.AllowedActions, "deliver") {
		t.Fatal("operate granted receive", v, e)
	}
	in := backoffice.OrderOperationInput{OrderID: one, Version: v.Version, Action: "deliver", Reason: "دریافت تمام اقلام توسط مشتری تأیید شد", AllItems: true}
	if _, e = h.s.TransitionOrder(ctx, seller, in, "seller-receive"); e != backoffice.ErrForbidden {
		t.Fatal(e)
	}
	// The normal admin role API accepts a separate scoped permission; no seed role is expanded.
	e = h.s.Execute(ctx, h.admin, backoffice.Command{IdempotencyKey: h.key(), Action: "role.create", Name: "دریافت مستقل آزمون", Scope: identity.ScopeStore, Permissions: []string{backoffice.OrdersReceive}})
	if e != nil {
		t.Fatal("admin could not define receive role", e)
	}
	w, _ := h.repo.Snapshot(ctx)
	role := w.Access.Roles[len(w.Access.Roles)-1]
	e = h.s.Execute(ctx, h.admin, backoffice.Command{IdempotencyKey: h.key(), Action: "user.role-grant", Target: seller.ID, StoreID: "store1", Value: role.ID})
	if e != nil {
		t.Fatal(e)
	}
	v, e = h.s.ReadOrderOperations(ctx, seller, one, "")
	if e != nil || !slices.Contains(v.AllowedActions, "deliver") {
		t.Fatal("grant not live", v, e)
	}
	v2, e := h.s.ReadOrderOperations(ctx, seller, two, "")
	if e != nil || slices.Contains(v2.AllowedActions, "deliver") {
		t.Fatal("cross-store union", v2, e)
	}
	foreign := in
	foreign.OrderID = two
	foreign.Version = v2.Version
	if _, e = h.s.TransitionOrder(ctx, seller, foreign, h.key()); e != backoffice.ErrForbidden {
		t.Fatal("cross-store receive", e)
	}
	for _, bad := range []backoffice.OrderOperationInput{
		{OrderID: one, Version: v.Version, Action: "deliver", AllItems: true, Reason: "  "},
		{OrderID: one, Version: v.Version, Action: "deliver", Reason: "دریافت ناقص"},
	} {
		if _, e = h.s.TransitionOrder(ctx, seller, bad, h.key()); e != backoffice.ErrInvalid {
			t.Fatal("invalid receipt", e)
		}
	}
	e = h.s.Execute(ctx, h.admin, backoffice.Command{IdempotencyKey: h.key(), Action: "user.role-revoke", Target: seller.ID, StoreID: "store1", Value: role.ID})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = h.s.TransitionOrder(ctx, seller, in, "seller-receive"); e != backoffice.ErrForbidden {
		t.Fatal("open form bypassed revoke", e)
	}
	e = h.s.Execute(ctx, h.admin, backoffice.Command{IdempotencyKey: h.key(), Action: "user.role-grant", Target: seller.ID, StoreID: "store1", Value: role.ID})
	if e != nil {
		t.Fatal(e)
	}
	before, _ := h.repo.Snapshot(ctx)
	first, e := h.s.TransitionOrder(ctx, seller, in, "seller-receive")
	v = decodeCommerce[backoffice.OrderOperationsView](t, first, e)
	again, e := h.s.TransitionOrder(ctx, seller, in, "seller-receive")
	if e != nil || !bytes.Equal(first, again) {
		t.Fatal("non-idempotent receipt", e)
	}
	if _, e = h.s.TransitionOrder(ctx, seller, in, h.key()); e != backoffice.ErrConflict {
		t.Fatal("stale receipt", e)
	}
	after, _ := h.repo.Snapshot(ctx)
	last := after.Commerce.Purchases[0].Events[len(after.Commerce.Purchases[0].Events)-1]
	audit := after.Audit[len(after.Audit)-1]
	if v.Status != "delivered" || last.ActorID != seller.ID || last.ActorKind != "seller" || !last.AllItems || last.Reason != in.Reason || last.FromStatus != "shipped" || last.ToStatus != "delivered" || last.At.IsZero() {
		t.Fatal("missing receipt history", last)
	}
	if audit.StoreID != "store1" || audit.Before["status"] != "shipped" || audit.After["all_items"] != "true" || audit.Actor != seller.ID || audit.Target != one {
		t.Fatal("missing scoped audit", audit)
	}
	if len(before.Commerce.Entries) != len(after.Commerce.Entries) || len(before.Commerce.Purchases[0].Events)+1 != len(after.Commerce.Purchases[0].Events) || after.Commerce.Purchases[0].OrderState != "processing" {
		t.Fatal("duplicate finance/event or premature parent completion")
	}
	e = h.s.Execute(ctx, h.admin, backoffice.Command{IdempotencyKey: h.key(), Action: "user.role-revoke", Target: seller.ID, StoreID: "store1", Value: role.ID})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = h.s.TransitionOrder(ctx, seller, in, "seller-receive"); e != backoffice.ErrForbidden {
		t.Fatal("replay bypassed revoke", e)
	}
	operationStep(t, h, h.admin, two, "deliver")
	rows, e := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	if e != nil || rows[0].OrderStatus != "completed" {
		t.Fatal("admin substitution failed", e)
	}
}

func TestConcurrentSellerReceiptOnlyCommitsOnce(t *testing.T) {
	h, p := paidOperationsHarness(t)
	ctx := context.Background()
	id := p.OrderIDs[0]
	for _, action := range []string{"start", "supply", "pack", "ship"} {
		operationStep(t, h, h.admin, id, action)
	}
	seller := h.ops
	seller.Surface = identity.SurfaceSeller
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: seller.ID, StoreID: "store1"})
		w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{ID: "receiver", Scope: identity.ScopeStore, Permissions: []string{"orders.read", backoffice.OrdersReceive}})
		w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: seller.ID, StoreID: "store1", RoleID: "receiver"})
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	v, _ := h.s.ReadOrderOperations(ctx, seller, id, "")
	in := backoffice.OrderOperationInput{OrderID: id, Version: v.Version, Action: "deliver", Reason: "دریافت کامل ساختگی", AllItems: true}
	results := make(chan error, 2)
	for _, key := range []string{"receive-a", "receive-b"} {
		go func() { _, e := h.s.TransitionOrder(ctx, seller, in, key); results <- e }()
	}
	a, b := <-results, <-results
	if !(a == nil && b == backoffice.ErrConflict || b == nil && a == backoffice.ErrConflict) {
		t.Fatal(a, b)
	}
}

func TestSellerReceiptRequiresShippedStageAndCurrentMembership(t *testing.T) {
	h, p := paidOperationsHarness(t)
	ctx := context.Background()
	seller := h.ops
	seller.Surface = identity.SurfaceSeller
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: seller.ID, StoreID: "store1"})
		w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{ID: "receiver", Scope: identity.ScopeStore, Permissions: []string{"orders.read", backoffice.OrdersReceive}})
		w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: seller.ID, StoreID: "store1", RoleID: "receiver"})
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	v, _ := h.s.ReadOrderOperations(ctx, seller, p.OrderIDs[0], "")
	in := backoffice.OrderOperationInput{OrderID: v.ID, Version: v.Version, Action: "deliver", Reason: "آزمون", AllItems: true}
	if _, e := h.s.TransitionOrder(ctx, seller, in, h.key()); e != backoffice.ErrConflict {
		t.Fatal("receipt before dispatch", e)
	}
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.StoreMemberships = slices.DeleteFunc(w.StoreMemberships, func(m identity.StoreMembership) bool { return m.UserID == seller.ID && m.StoreID == "store1" })
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if _, e := h.s.TransitionOrder(ctx, seller, in, h.key()); e != backoffice.ErrNotFound {
		t.Fatal("orphan grant bypassed membership", e)
	}
}
