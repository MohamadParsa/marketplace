package backoffice_test

import (
	"context"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestShippingProposalNeverReplacesEffectivePublicOrApprovedTerms(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	seller := shippingSeller(h)
	h.add(t, h.buyer, "offer1", 1)
	h.add(t, h.buyer, "offer2", 1)
	method := methodInput("post")
	method.Name = "پست نمونه"
	method.FeeToman = "123"
	save := func(action string, version int) {
		t.Helper()
		in := shippingCommand(action, version)
		in.Reason = "تصمیم آزمایشی"
		if action == "draft" {
			in.Method = &method
		}
		actor := seller
		if action == "approve" || action == "reject" {
			actor = h.admin
		}
		if _, e := h.s.SaveStoreShipping(ctx, actor, in, h.key()); e != nil {
			t.Fatal(action, e)
		}
	}
	check := func(source, status, fee string, enabled bool) {
		t.Helper()
		dir, e := h.s.ReadStoreShipping(ctx, seller)
		if e != nil {
			t.Fatal(e)
		}
		row := dir.Stores[0].Methods[0]
		if row.EffectiveSource != source || row.Enabled != enabled || row.Draft == nil || row.Draft.Status != status {
			t.Fatal(row)
		}
		if enabled && (row.Effective == nil || row.Effective.FeeToman != fee) {
			t.Fatal(row)
		}
		if !enabled && (row.Effective != nil || row.UnavailableReason == "") {
			t.Fatal(row)
		}
		if enabled {
			q := h.quote(t, h.buyer, "local")
			if q.Shipments[0].FeeToman != fee || q.Shipments[1].FeeToman != "20000" {
				t.Fatal("checkout source crossed stores", q.Shipments)
			}
		}
	}
	save("draft", 0)
	check("public", "draft", "20000", true)
	save("submit", 1)
	check("public", "submitted", "20000", true)
	save("reject", 2)
	check("public", "rejected", "20000", true)
	save("draft", 3)
	save("submit", 4)
	save("approve", 5)
	check("custom", "approved", "123", true)
	q := h.quote(t, h.buyer, "local")
	p := h.accept(t, h.buyer, q)
	method.FeeToman = "456"
	save("draft", 6)
	save("submit", 7)
	dir, _ := h.s.ReadStoreShipping(ctx, seller)
	row := dir.Stores[0].Methods[0]
	if row.EffectiveSource != "custom" || row.Effective.FeeToman != "123" || row.Draft.Status != "submitted" {
		t.Fatal("pending replaced live", row)
	}
	save("disable", 8)
	check("unavailable", "submitted", "", false)
	save("draft", 9)
	check("unavailable", "draft", "", false)
	save("submit", 10)
	save("approve", 11)
	check("unavailable", "approved", "", false)
	save("enable", 12)
	dir, _ = h.s.ReadStoreShipping(ctx, seller)
	if dir.Stores[0].Methods[0].Effective.FeeToman != "456" {
		t.Fatal("explicit enable lost approved version")
	}
	w, _ := h.repo.Snapshot(ctx)
	if w.Orders[0].ShippingFee != 1230 || w.Orders[0].DispatchIdentifier != "tracking" || w.Orders[0].ShippingTerms.Fee != 1230 {
		t.Fatal("prior shipment rewritten")
	}
	rows, e := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	if e != nil || rows[0].Quote.Shipments[0].FeeToman != "123" {
		t.Fatal("accepted quote terms changed", e)
	}
	// Legacy first drafts saved with mode=custom also recover the unchanged public policy.
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.StoreShipping[0].Bindings[0].Live = nil
		w.Commerce.StoreShipping[0].Bindings[0].Mode = "custom"
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	w, _ = h.repo.Snapshot(ctx)
	effective, ok := backoffice.EffectiveStoreShipping(w, "store1", w.Commerce.Settings.Shipping[0])
	if !ok || commerce.Toman(effective.Fee) != "20000" {
		t.Fatal("legacy first-draft fallback", ok)
	}
}

func TestShippingIdentifierExplicitConfigurationAndLegacySnapshotSafety(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	for _, value := range []string{"", "guess-from-name", "Tracking"} {
		in := methodInput("bad-dispatch")
		in.DispatchIdentifier = value
		if _, e := h.s.SaveShippingMethod(ctx, h.admin, in, true, h.key()); e == nil {
			t.Fatal("missing/invalid identifier accepted", value)
		}
	}
	for _, value := range []string{"tracking", "delivery", "none"} {
		in := methodInput("explicit-" + value)
		in.DispatchIdentifier = value
		if _, e := h.s.SaveShippingMethod(ctx, h.admin, in, true, h.key()); e != nil {
			t.Fatal(value, e)
		}
	}
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Settings.Shipping[0].DispatchIdentifier = ""
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	dir, e := h.s.ReadStoreShipping(ctx, h.admin)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range dir.Stores {
		for _, m := range s.Methods {
			if m.Base.ID == "post" && (m.Effective != nil || m.UnavailableReason == "") {
				t.Fatal("legacy silently guessed", m)
			}
		}
	}
	w, _ := h.repo.Snapshot(ctx)
	if w.Commerce.Settings.Shipping[0].DispatchIdentifier != "" {
		t.Fatal("old config backfilled")
	}
	in := methodInput("post")
	in.Name = "پست نمونه"
	in.DispatchIdentifier = "delivery"
	if _, e = h.s.SaveShippingMethod(ctx, h.admin, in, false, h.key()); e != nil {
		t.Fatal("admin could not explicitly fix legacy", e)
	}
}
