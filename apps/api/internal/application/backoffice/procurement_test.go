package backoffice_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func setProcurementOffer(t *testing.T, h *commerceHarness, id string, cost int64) {
	t.Helper()
	ctx := context.Background()
	w, e := h.repo.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for _, o := range w.Offers {
		if o.ID != id {
			continue
		}
		e = h.s.Execute(ctx, h.admin, backoffice.Command{Action: "offer.price.update", Target: id, Version: o.Version, IdempotencyKey: h.key(),
			Offer: &backoffice.OfferInput{Price: &o.Price, PurchaseCost: &cost}})
		if e != nil {
			t.Fatal(e)
		}
		return
	}
	t.Fatal("fixture offer not found")
}

func TestProcurementOfferValidationAndRollout(t *testing.T) {
	h, ctx := newCommerceHarness(t), context.Background()
	page, err := h.s.MissingOfferCosts(ctx, h.ops, backoffice.MissingCostQuery{StoreID: "store1", CategoryID: "gold", Active: "active", Limit: 5})
	if err != nil || len(page.Items) != 1 || page.Items[0].OfferID != "gold-offer" || page.ActiveMissing != 3 {
		t.Fatalf("report: %+v %v", page, err)
	}
	c := backoffice.Command{Action: "offer.price.update", Target: "offer1", Version: 1, IdempotencyKey: h.key(), Offer: &backoffice.OfferInput{Price: pricePtr(1100000), PurchaseCost: pricePtr(0)}}
	if err := h.s.Execute(ctx, h.ops, c); !errors.Is(err, backoffice.ErrInvalidPurchaseCost) {
		t.Fatalf("invalid supplied cost: %v", err)
	}
	c.IdempotencyKey, c.Offer.PurchaseCost = h.key(), nil
	if err := h.s.Execute(ctx, h.ops, c); err != nil {
		t.Fatalf("price change without cost: %v", err)
	}

	// Previously enabled policy must not prevent an order from being registered.
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Procurement = &backoffice.ProcurementState{RequireAtCheckout: true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.add(t, h.buyer, "offer1", 1)
	old := h.accept(t, h.buyer, h.quote(t, h.buyer, "local"))
	result, err := h.s.ReadOrderProcurement(ctx, h.finance, old.ID)
	if err != nil || len(result.Lines) != 1 || result.Lines[0].PurchaseCost != nil {
		t.Fatalf("optional cost snapshot: %+v %v", result, err)
	}
	setProcurementOffer(t, h, "offer1", 8000000)
	latest, err := h.s.ReadOrderProcurement(ctx, h.finance, old.ID)
	if err != nil || latest.Lines[0].PurchaseCost != nil {
		t.Fatal("backfilled old cost", err)
	}
}

func TestProcurementImmutableCostAndActualSupplyHistory(t *testing.T) {
	h, ctx := newCommerceHarness(t), context.Background()
	setProcurementOffer(t, h, "offer1", 8000000)
	setProcurementOffer(t, h, "offer2", 6500000)
	h.add(t, h.buyer, "offer1", 2)
	q := h.quote(t, h.buyer, "local")
	// The order snapshot records the value at acceptance, not a browser or preview value.
	first := h.accept(t, h.buyer, q)
	before, err := h.s.ReadOrderProcurement(ctx, h.finance, first.ID)
	if err != nil || len(before.Lines) != 1 || before.Lines[0].PurchaseCost == nil || *before.Lines[0].PurchaseCost != 8000000 || before.Lines[0].OfferVersion < 2 || before.Lines[0].StoreID != "store1" || before.Lines[0].VariantID != "phone-v" {
		t.Fatalf("invalid capture %+v %v", before, err)
	}
	setProcurementOffer(t, h, "offer1", 9000000)
	b, e := h.s.CreateQuote(ctx, h.buyer, backoffice.QuoteInput{PurchaseID: first.ID, AddressID: q.Address.ID, Shipping: map[string]string{"store1": "post"}, PaymentMethodID: "local"}, h.key())
	again := h.accept(t, h.buyer, decodeCommerce[backoffice.QuoteView](t, b, e))
	if again.ID != first.ID {
		t.Fatal("did not retry the same purchase")
	}
	h.add(t, h.other, "offer1", 1)
	second := h.accept(t, h.other, h.quote(t, h.other, "local"))
	after, _ := h.s.ReadOrderProcurement(ctx, h.admin, again.ID)
	next, _ := h.s.ReadOrderProcurement(ctx, h.admin, second.ID)
	if *after.Lines[0].PurchaseCost != 8000000 || *next.Lines[0].PurchaseCost != 9000000 {
		t.Fatal("purchase costs changed across orders", after, next)
	}
	w, _ := h.repo.Snapshot(ctx)
	history := w.Procurement.OfferHistory["offer1"]
	if len(history) != 2 || history[1].Previous == nil || *history[1].Previous != 8000000 || history[1].Actor != h.admin.ID || history[1].StoreID != "store1" || history[1].At.IsZero() || w.Procurement.Offers["offer2"] != 6500000 {
		t.Fatalf("private history: %+v", history)
	}
	if _, err := h.s.ReadOrderProcurement(ctx, h.ops, first.ID); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("operations must not read costs: %v", err)
	}
	if _, err := h.s.ReadOrderProcurement(ctx, h.buyer, first.ID); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("buyer must not read costs: %v", err)
	}
	payload, _ := json.Marshal(again)
	panel, err := h.s.Read(ctx, h.admin)
	if err != nil || panel.Procurement != nil || bytes.Contains(payload, []byte("purchase_cost")) {
		t.Fatal("private procurement leaked")
	}

	in := backoffice.ProcurementInput{ItemID: before.Lines[0].ItemID, Quantity: 1, SupplierID: "store2", UnitToman: "870000.5", Reason: "تأمین جایگزین", Document: "TEST-1"}
	key := h.key()
	raw, err := h.s.RecordActualSupplyCost(ctx, h.finance, first.ID, in, key)
	initial := decodeCommerce[backoffice.ActualSupplyCost](t, raw, err)
	raw, err = h.s.RecordActualSupplyCost(ctx, h.finance, first.ID, in, key)
	replay := decodeCommerce[backoffice.ActualSupplyCost](t, raw, err)
	if initial.ID != replay.ID || initial.UnitCost != 8700005 || initial.Actor != h.finance.ID || initial.SupplierID != "store2" {
		t.Fatalf("bad entry %+v", replay)
	}
	in.Quantity = 2
	if _, err = h.s.RecordActualSupplyCost(ctx, h.finance, first.ID, in, h.key()); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatal("quantity bound", err)
	}
	in.ReplacesID = initial.ID
	in.UnitToman = "880000"
	in.Reason = "اصلاح سند"
	raw, err = h.s.RecordActualSupplyCost(ctx, h.finance, first.ID, in, h.key())
	fixed := decodeCommerce[backoffice.ActualSupplyCost](t, raw, err)
	final, _ := h.s.ReadOrderProcurement(ctx, h.finance, first.ID)
	orders, _ := h.s.ReadPurchases(ctx, h.buyer, first.ID)
	if fixed.ReplacesID != initial.ID || len(final.Lines[0].Actual) != 2 || *final.Lines[0].PurchaseCost != 8000000 || orders[0].Quote.TotalToman != first.Quote.TotalToman {
		t.Fatal("actual entry changed history or charged price")
	}
}
