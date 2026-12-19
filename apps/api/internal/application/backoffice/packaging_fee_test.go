package backoffice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestPackagingFeePerStoreWithCollectAndHistoricalTotals(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	settings, err := h.s.ReadCommerceSettings(ctx, h.admin)
	if err != nil {
		t.Fatal(err)
	}
	fee := "۵۰۰۰۰"
	input := backoffice.CommerceSettingsInput{Version: settings.Version, PackagingFeeToman: &fee}
	if _, err = h.s.SaveCommerceSettings(ctx, h.buyer, input, "customer"); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("customer changed default", err)
	}
	body, err := h.s.SaveCommerceSettings(ctx, h.admin, input, "admin")
	stored := decodeCommerce[backoffice.CommerceSettingsView](t, body, err)
	if stored.PackagingFeeToman != "50000" {
		t.Fatal(stored.PackagingFeeToman)
	}
	seller := shippingSeller(h)
	specific := "75000"
	change := backoffice.StoreShippingCommand{Action: "packaging-fee", PackagingFeeToman: &specific, Stores: []backoffice.StoreShippingTarget{{ID: "store2", Version: 0}}}
	if _, err = h.s.SaveStoreShipping(ctx, seller, change, "other"); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("seller changed other store", err)
	}
	change.Stores[0].ID = "store1"
	rows, err := h.s.SaveStoreShipping(ctx, seller, change, "store-one")
	if err != nil || len(rows.Stores) != 1 || rows.Stores[0].PackagingFeeToman == nil || *rows.Stores[0].PackagingFeeToman != "75000" {
		t.Fatal(rows, err)
	}
	if _, err = h.s.SaveStoreShipping(ctx, seller, change, "store-one"); err != nil {
		t.Fatal("safe replay", err)
	}
	if _, err = h.s.SaveStoreShipping(ctx, seller, change, "stale"); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatal("stale change", err)
	}
	if err = h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Settings.Shipping[0].CollectionMode = "collect"
		w.Commerce.Settings.Shipping[0].Fee = 0
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.add(t, h.buyer, "offer1", 1)
	h.add(t, h.buyer, "gold-offer", 1)
	h.add(t, h.buyer, "offer2", 1)
	q := h.v2Quote(t, h.buyer, h.v2Input(t, h.buyer))
	if q.PackagingToman != "125000" || q.ShippingToman != "0" || q.TotalToman != "445000" || q.FundingToman != q.TotalToman || len(q.Shipments) != 2 || q.Shipments[0].PackagingFeeToman != "75000" || q.Shipments[1].PackagingFeeToman != "50000" {
		t.Fatal(q)
	}
	saved := h.v2Accept(t, h.buyer, q)
	before, err := h.repo.Snapshot(ctx)
	if err != nil || len(before.Orders) != 2 || before.Orders[0].PackagingFee != 750000 || before.Orders[1].PackagingFee != 500000 || before.Orders[0].ShippingFee != 0 {
		t.Fatal(before.Orders, err)
	}
	zero := "0"
	change.PackagingFeeToman = &zero
	change.Stores[0].Version = rows.Stores[0].Version
	rows, err = h.s.SaveStoreShipping(ctx, seller, change, "explicit-zero")
	if err != nil || rows.Stores[0].PackagingFeeToman == nil || *rows.Stores[0].PackagingFeeToman != "0" {
		t.Fatal(rows, err)
	}
	inherit := ""
	change.PackagingFeeToman = &inherit
	change.Stores[0].Version = rows.Stores[0].Version
	rows, err = h.s.SaveStoreShipping(ctx, seller, change, "inherit")
	if err != nil || rows.Stores[0].PackagingFeeToman != nil || rows.PackagingFeeToman != "50000" {
		t.Fatal(rows, err)
	}
	state, err := h.repo.Snapshot(ctx)
	if err != nil || len(state.Commerce.Purchases) != 1 || state.Commerce.Purchases[0].ID != saved.ID || state.Commerce.Quotes[0].PackagingTotal != commerce.Amount(1250000) {
		t.Fatal("stored quote changed", err)
	}
}
