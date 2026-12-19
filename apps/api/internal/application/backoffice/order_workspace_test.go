package backoffice_test

import (
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
	"strings"
	"testing"
	"time"
)

func TestOrderWorkspaceServerFiltersBoundedRowsAliasesAndPrivacy(t *testing.T) {
	h, p := paidOperationsHarness(t)
	ctx := context.Background()
	q := backoffice.OrderWorkspaceQuery{Size: 1, Store: "store1", Payment: "paid", Order: "placed", Fulfillment: "awaiting-supply", Search: "۱۰۰۰"}
	page, e := h.s.QueryOrderWorkspace(ctx, h.ops, q)
	if e != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Groups != 2 {
		t.Fatal(page, e)
	}
	if page.Queues.AwaitingSupply != 1 {
		t.Fatal("queue count must include all matching orders before pagination", page.Queues)
	}
	date := page.Items[0].CreatedAt.In(time.FixedZone("Tehran", 3*3600+1800)).Format(time.DateOnly)
	exact := backoffice.OrderWorkspaceQuery{Size: 20, Number: "۱۰۰۰", Vitrine: "main", From: date, To: date}
	filtered, err := h.s.QueryOrderWorkspace(ctx, h.ops, exact)
	if err != nil || filtered.Total != 1 || filtered.Items[0].ID != p.ID || len(filtered.Vitrines) == 0 {
		t.Fatal(filtered, err)
	}
	exact.From = "2099-12-01"
	exact.To = ""
	filtered, err = h.s.QueryOrderWorkspace(ctx, h.ops, exact)
	if err != nil || filtered.Total != 0 {
		t.Fatal(filtered, err)
	}
	exact.To = date
	if _, err := h.s.QueryOrderWorkspace(ctx, h.ops, exact); err != backoffice.ErrInvalid {
		t.Fatal(err)
	}
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Quotes[0].Lines[0].ImageURL = "/catalog/icons/snapshot-photo"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	items, err := h.s.ReadOrderWorkspaceItems(ctx, h.ops, p.Number)
	if err != nil || len(items) != 2 || items[0].Quantity < 1 || items[0].ImageURL != "/catalog/icons/snapshot-photo" {
		t.Fatal(items, err)
	}
	if _, err := h.s.ReadOrderWorkspaceItems(ctx, h.buyer, p.ID); err != backoffice.ErrForbidden {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(page)
	for _, secret := range []string{"credit_sources", "address", "receipt", "4242424242424242"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("list private data", secret)
		}
	}
	q.Order = "completed"
	page, e = h.s.QueryOrderWorkspace(ctx, h.ops, q)
	if e != nil || page.Total != 0 {
		t.Fatal("independent stage filter", page, e)
	}
	for _, alias := range []string{p.ID, p.Number, p.OrderIDs[0]} {
		detail, e := h.s.ReadOrderWorkspace(ctx, h.ops, alias)
		if e != nil || detail.Purchase == nil || detail.Purchase.ID != p.ID || detail.Permissions[backoffice.CommerceOrdersConfirm] || len(detail.Purchase.Deposits) > 0 || detail.Purchase.WalletBalanceToman != "" || len(detail.Purchase.CreditSources) > 0 || detail.Purchase.Quote.Destination.CardNumber != "" || len(detail.Purchase.Events) > 0 {
			t.Fatal("alias or privacy", detail, e)
		}
	}
	if _, e = h.s.QueryOrderWorkspace(ctx, h.buyer, backoffice.OrderWorkspaceQuery{Size: 20}); e != backoffice.ErrForbidden {
		t.Fatal(e)
	}
	if _, e = h.s.QueryOrderWorkspace(ctx, h.ops, backoffice.OrderWorkspaceQuery{Size: 101}); e != backoffice.ErrInvalid {
		t.Fatal(e)
	}
	if e = h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Products[0].ImageID = "legacy-photo"
		w.IconMedia = append(w.IconMedia, catalog.IconMedia{ID: "legacy-photo", Stored: true})
		w.Orders = append(w.Orders, orders.Order{ID: "legacy-preserved", StoreID: "store1", Status: "delivered", Payment: "paid", Items: []orders.Item{{ID: "old-item", ProductID: w.Products[0].ID, Quantity: 1, UnitPrice: 1000}}})
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	detail, e := h.s.ReadOrderWorkspace(ctx, h.admin, "legacy-preserved")
	if e != nil || !detail.Legacy || detail.Purchase != nil {
		t.Fatal("legacy fabricated", detail, e)
	}
	oldItems, err := h.s.ReadOrderWorkspaceItems(ctx, h.admin, "legacy-preserved")
	if err != nil || len(oldItems) != 1 || oldItems[0].UnitToman != "100" || oldItems[0].ImageURL != "/catalog/icons/legacy-photo" {
		t.Fatal(oldItems, err)
	}
	page, e = h.s.QueryOrderWorkspace(ctx, h.admin, backoffice.OrderWorkspaceQuery{Size: 1, Page: 1})
	if e != nil || page.Total != 2 || len(page.Items) != 1 || !page.Items[0].Legacy {
		t.Fatal("legacy/pagination", page, e)
	}
}

func TestOrderWorkspaceExactMobileFilterNormalizesBeforePagination(t *testing.T) {
	h, p := paidOperationsHarness(t)
	ctx := context.Background()
	if e := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		for i := range w.Users {
			if w.Users[i].ID == h.buyer.ID {
				w.Users[i].Phone = "09000000111"
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	quick, e := h.s.QueryOrderWorkspace(ctx, h.admin, backoffice.OrderWorkspaceQuery{Search: "۰۹۰۰۰۰۰۰۱۱۱", Size: 1})
	if e != nil || quick.Total != 1 || quick.Items[0].ID != p.ID {
		t.Fatal("unified phone search", quick, e)
	}
	quick, e = h.s.QueryOrderWorkspace(ctx, h.admin, backoffice.OrderWorkspaceQuery{Search: "not-an-order", Size: 1})
	if e != nil || quick.Total != 0 || quick.Queues.AwaitingSupply != 1 {
		t.Fatal("queue counts must survive a filter with no results", quick, e)
	}
	for _, mobile := range []string{"09000000111", "۰۹۰۰۰۰۰۰۱۱۱", "٠٩٠٠٠٠٠٠١١١", "+989000000111"} {
		page, e := h.s.QueryOrderWorkspace(ctx, h.admin, backoffice.OrderWorkspaceQuery{Mobile: mobile, Payment: "paid", Store: "store1", Size: 1})
		if e != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != p.ID {
			t.Fatal(mobile, page, e)
		}
	}
	page, e := h.s.QueryOrderWorkspace(ctx, h.admin, backoffice.OrderWorkspaceQuery{Mobile: "09000000112", Size: 1})
	if e != nil || page.Total != 0 {
		t.Fatal("foreign mobile", page, e)
	}
	if _, e = h.s.QueryOrderWorkspace(ctx, h.admin, backoffice.OrderWorkspaceQuery{Mobile: "111", Size: 20}); e != backoffice.ErrInvalid {
		t.Fatal(e)
	}
	if _, e = h.s.QueryOrderWorkspace(ctx, h.buyer, backoffice.OrderWorkspaceQuery{Mobile: "09000000111", Size: 20}); e != backoffice.ErrForbidden {
		t.Fatal(e)
	}
	seller := h.buyer
	seller.Surface = "seller"
	if _, e = h.s.QueryOrderWorkspace(ctx, seller, backoffice.OrderWorkspaceQuery{Mobile: "09000000111", Size: 20}); e != backoffice.ErrForbidden {
		t.Fatal(e)
	}
}
