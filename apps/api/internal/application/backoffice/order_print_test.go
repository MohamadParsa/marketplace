package backoffice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

func TestOrderPrintPaidPurchaseOwnershipAndSellerScope(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Offers[0].RegularPrice = 1100000
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.add(t, h.buyer, "offer1", 2)
	h.add(t, h.buyer, "offer2", 1)
	first := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	if _, err := h.s.ReadOrderPrint(ctx, h.buyer, []string{first.Number}, false); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("unpaid invoice: %v", err)
	}

	h.add(t, h.other, "offer1", 1)
	second := h.accept(t, h.other, h.quote(t, h.other, "card-transfer"))
	var seller identity.User
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{ID: "print-reader", Name: "آزمون", Scope: identity.ScopeStore, Permissions: []string{"orders.read"}, Version: 1})
		w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: "seller-test", RoleID: "print-reader", StoreID: "store1"})
		w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: "seller-test", StoreID: "store1"})
		for _, user := range w.Users {
			if user.ID == "seller-test" {
				seller = identity.User{ID: user.ID, Surface: identity.SurfaceSeller, Active: user.Active, AccessVersion: user.AccessVersion}
			}
		}
		confirmed := h.clock.now
		for i := range w.Commerce.Purchases {
			w.Commerce.Purchases[i].Status, w.Commerce.Purchases[i].ConfirmedAt = "confirmed", &confirmed
		}
		w.Commerce.Settings.Business.Name = "چریوای نمونه"
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	invoices, err := h.s.ReadOrderPrint(ctx, h.buyer, []string{first.Number}, false)
	if err != nil || len(invoices) != 1 {
		t.Fatal(invoices, err)
	}
	full := invoices[0]
	if full.Platform.Name != "چریوای نمونه" || len(full.Lines) != 2 || full.Total != 3600000 {
		t.Fatalf("whole invoice lines and recorded totals: %+v", full)
	}
	if _, err := h.s.ReadOrderPrint(ctx, h.other, []string{first.Number}, false); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("foreign customer order: %v", err)
	}
	if _, err := h.s.ReadOrderPrint(ctx, h.admin, []string{first.Number}, true); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("admin label: %v", err)
	}
	if _, err := h.s.ReadOrderPrint(ctx, seller, []string{first.ID + ":store2"}, false); !errors.Is(err, backoffice.ErrNotFound) {
		t.Fatalf("foreign seller: %v", err)
	}
	storeCopy, err := h.s.ReadOrderPrint(ctx, seller, []string{first.ID + ":store1"}, false)
	if err != nil || len(storeCopy) != 1 {
		t.Fatal(storeCopy, err)
	}
	one := storeCopy[0]
	if !one.SellerCopy || len(one.Sellers) != 1 || len(one.Lines) != 1 || one.Total != 2200000 || one.Lines[0].Discount != 200000 || one.Buyer.Phone != "" || strings.Contains(one.Lines[0].Seller, "دو") {
		t.Fatalf("seller invoice scope: %+v", one)
	}
	shipmentIDs := []string{first.ID + ":store1"}
	if _, err := h.s.ReadOrderPrint(ctx, seller, shipmentIDs, true); !errors.Is(err, backoffice.ErrSenderAddressIncomplete) {
		t.Fatalf("label with missing sender address: %v", err)
	}
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Stores {
			if w.Stores[i].ID == "store1" {
				w.Stores[i].Profile = &store.Profile{Address: "نشانی فرستندهٔ نمونه", PostalCode: "0123456789"}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	labels, err := h.s.ReadOrderPrint(ctx, seller, shipmentIDs, true)
	if err != nil || len(labels) != 1 || labels[0].Recipient.PostalCode == "" || labels[0].Recipient.Phone == "" ||
		labels[0].Recipient.Address == "" || len(labels[0].Sellers) != 1 || len(labels[0].Lines) != 0 ||
		labels[0].ShipmentNumber == "" || labels[0].Sellers[0].Address != "نشانی فرستندهٔ نمونه" {
		t.Fatalf("postal label: %+v, %v", labels, err)
	}
	batch, err := h.s.ReadOrderPrint(ctx, h.admin, []string{first.Number, second.ID, first.ID}, false)
	if err != nil || len(batch) != 2 || batch[0].Number != first.Number || batch[1].Number != second.Number {
		t.Fatalf("admin batch: %+v, %v", batch, err)
	}
}
