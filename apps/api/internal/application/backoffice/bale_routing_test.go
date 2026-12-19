package backoffice_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestBaleGroupMigrationAndExclusiveRouting(t *testing.T) {
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	secret := "1234:fixture_bale_multigroup"
	legacy := backoffice.IntegrationSettingsInput{Bale: &backoffice.BaleSettingsInput{
		Enabled: true, ChatID: "-101", BackofficeURL: "https://admin.example.test", Token: secret, Events: []string{backoffice.BaleGeneralTicket, backoffice.BaleGeneralReply},
	}}
	raw, err := h.s.SaveIntegrationSettings(ctx, h.admin, legacy, h.key())
	saved := decodeCommerce[backoffice.IntegrationSettingsView](t, raw, err)
	if len(saved.Bale.Groups) != 1 || !saved.Bale.Groups[0].Enabled || len(saved.Bale.Groups[0].Events) != 4 || strings.Contains(string(raw), secret) {
		t.Fatal("legacy configuration lost")
	}
	raw, err = h.s.CreateTicket(ctx, h.buyer, backoffice.CreateTicketInput{Subject: "آزمون محرمانه", Body: "PRIVATE-TEST-MESSAGE"}, "legacy-ticket")
	first := decodeCommerce[backoffice.TicketMutationResult](t, raw, err)
	w, _ := h.repo.Snapshot(ctx)
	legacyMessage := w.Commerce.Messages[0]
	group := commerce.BaleGroup{Title: "عملیات", ChatID: "-202", Enabled: true, Events: []string{backoffice.BaleGeneralTicket}}
	add := backoffice.BaleGroupChange{Version: saved.Version, Group: group}
	if _, err = h.s.ChangeBaleGroup(ctx, h.ops, add, "unauthorized"); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err = h.s.ChangeBaleGroup(ctx, h.admin, add, "conflict"); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatal("duplicate ownership", err)
	}
	group.Events = []string{backoffice.BaleStockStoreZero}
	add.Group = group
	raw, err = h.s.ChangeBaleGroup(ctx, h.admin, add, "new-group")
	result := decodeCommerce[backoffice.BaleGroupResult](t, raw, err)
	if duplicate, err := h.s.ChangeBaleGroup(ctx, h.admin, add, "new-group"); err != nil || string(duplicate) != string(raw) {
		t.Fatal("idempotency", err)
	}
	if token, ok, err := h.s.BaleMessageCredentials(ctx, legacyMessage); err != nil || !ok || token != secret {
		t.Fatal("migration broke pending messages", err)
	}
	snapshot, err := h.s.ReadIntegrationSettings(ctx, h.admin)
	if err != nil || len(snapshot.Bale.Groups) != 2 {
		t.Fatal(snapshot, err)
	}
	oldGroup := snapshot.Bale.Groups[0]
	oldGroup.Events = []string{backoffice.BaleOrderTicket}
	raw, err = h.s.ChangeBaleGroup(ctx, h.admin, backoffice.BaleGroupChange{Version: result.Version, Group: oldGroup}, "free-event")
	update := decodeCommerce[backoffice.BaleGroupResult](t, raw, err)
	result.Group.Events = append(result.Group.Events, backoffice.BaleGeneralTicket)
	raw, err = h.s.ChangeBaleGroup(ctx, h.admin, backoffice.BaleGroupChange{Version: update.Version, Group: result.Group}, "move-event")
	moved := decodeCommerce[backoffice.BaleGroupResult](t, raw, err)
	raw, err = h.s.CreateTicket(ctx, h.buyer, backoffice.CreateTicketInput{Subject: "پرسش دوم", Body: "PRIVATE-SECOND-MESSAGE"}, "new-ticket")
	second := decodeCommerce[backoffice.TicketMutationResult](t, raw, err)
	w, _ = h.repo.Snapshot(ctx)
	if len(w.Commerce.Messages) != 2 || w.Commerce.Messages[0].Status != "cancelled" ||
		!strings.Contains(w.Commerce.Messages[0].Text, first.ID) || w.Commerce.Messages[1].Recipient != "-202" ||
		!strings.Contains(w.Commerce.Messages[1].Text, second.ID) || strings.Contains(w.Commerce.Messages[1].Text, "PRIVATE") {
		t.Fatal("wrong routing or replay")
	}
	raw, err = h.s.ChangeBaleGroup(ctx, h.admin, backoffice.BaleGroupChange{Version: moved.Version, Group: moved.Group, Remove: true}, "remove-group")
	removed := decodeCommerce[backoffice.BaleGroupResult](t, raw, err)
	if !removed.Removed {
		t.Fatal("group was not deleted")
	}
	if _, ok, err := h.s.BaleMessageCredentials(ctx, w.Commerce.Messages[1]); ok || err != nil {
		t.Fatal("removed destination can still receive", err)
	}
}

func TestBaleStockStoreAndGlobalZeroTransitions(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.Integrations = &commerce.Integrations{BaleGroups: []commerce.BaleGroup{
			{ID: "store", ChatID: "-101", Enabled: true, Events: []string{backoffice.BaleStockStoreZero}},
			{ID: "global", ChatID: "-202", Enabled: true, Events: []string{backoffice.BaleStockGlobalZero}},
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	zero := 0
	command := backoffice.Command{Action: "offer.stock.update", Target: "offer1", Version: 1, Offer: &backoffice.OfferInput{Stock: &zero}, IdempotencyKey: "first-stock-zero"}
	if err := h.s.Execute(ctx, h.admin, command); err != nil {
		t.Fatal(err)
	}
	if err := h.s.Execute(ctx, h.admin, command); err != nil {
		t.Fatal(err)
	}
	w, _ := h.repo.Snapshot(ctx)
	if len(w.Commerce.Messages) != 1 || w.Commerce.Messages[0].Event != backoffice.BaleStockStoreZero {
		t.Fatal("expected only the first store notice")
	}
	command.Target = "offer2"
	command.IdempotencyKey = "last-stock-zero"
	if err := h.s.Execute(ctx, h.admin, command); err != nil {
		t.Fatal(err)
	}
	command.IdempotencyKey = "still-zero"
	command.Version = 2
	if err := h.s.Execute(ctx, h.admin, command); err != nil {
		t.Fatal(err)
	}
	w, _ = h.repo.Snapshot(ctx)
	if len(w.Commerce.Messages) != 3 {
		t.Fatal("expected two store events and one global event", len(w.Commerce.Messages))
	}
	totals := map[string]int{}
	for _, m := range w.Commerce.Messages {
		totals[m.Recipient]++
		if !strings.Contains(m.Text, "/products/phone") {
			t.Fatal("missing catalog link")
		}
	}
	if totals["-101"] != 2 || totals["-202"] != 1 {
		t.Fatal(totals)
	}
}

func TestBaleStockAlertAfterPaidOrderNotReservation(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Offers[0].Stock = 1
		w.Offers[1].Stock = 0
		w.Commerce.Integrations = &commerce.Integrations{BaleGroups: []commerce.BaleGroup{
			{ID: "global", ChatID: "-302", Enabled: true, Events: []string{backoffice.BaleStockGlobalZero}},
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.add(t, h.buyer, "offer1", 1)
	p := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	w, _ := h.repo.Snapshot(ctx)
	if slices.ContainsFunc(w.Commerce.Messages, func(m commerce.Message) bool { return m.Channel == "bale" && m.Event == backoffice.BaleStockGlobalZero }) || w.Offers[0].Stock != 1 || w.Offers[0].Reserved != 1 {
		t.Fatal("reserving the final unit must not announce physical stock zero")
	}
	h.approve(t, h.deposit(t, h.buyer, p.ID, "card-transfer", "150000", "BALE-STOCK-TEST"))
	purchases, err := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	if err != nil || len(purchases) != 1 {
		t.Fatal(err)
	}
	if _, err := h.s.ConfirmPurchase(ctx, h.finance, backoffice.PurchaseAdminInput{ID: p.ID, Version: purchases[0].Version}, h.key()); err != nil {
		t.Fatal(err)
	}
	w, _ = h.repo.Snapshot(ctx)
	var bale []commerce.Message
	for _, message := range w.Commerce.Messages {
		if message.Channel == "bale" {
			bale = append(bale, message)
		}
	}
	if len(bale) != 1 || bale[0].Event != backoffice.BaleStockGlobalZero || w.Offers[0].Stock != 0 {
		t.Fatalf("confirmed payment should post exactly one stock transition; bale count=%d stock=%d", len(bale), w.Offers[0].Stock)
	}
}

func TestBaleToleranceAlertsUseExactExistingRules(t *testing.T) {
	cases := []struct {
		name           string
		price, regular int64
		want           []string
	}{
		{"exact-price-boundary", 11000, 0, nil}, {"below", 8999, 0, []string{backoffice.BalePriceLow}},
		{"above", 11001, 0, []string{backoffice.BalePriceHigh}},
		{"discount-only", 9799, 10000, []string{backoffice.BaleDiscountOutlier}},
		{"above-and-discount", 10000, 14000, []string{backoffice.BalePriceHigh, backoffice.BaleDiscountOutlier}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, repo := toleranceService(t, 1000, 200)
			if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
				if w.Commerce == nil {
					w.Commerce = &commerce.State{}
				}
				w.Commerce.Integrations = &commerce.Integrations{BaleGroups: []commerce.BaleGroup{
					{ID: "price", ChatID: "-1", Enabled: true, Events: []string{backoffice.BalePriceHigh, backoffice.BalePriceLow}},
					{ID: "discount", ChatID: "-2", Enabled: true, Events: []string{backoffice.BaleDiscountOutlier}},
				}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			cmd := toleranceCommand(tc.price, tc.regular, "catalog-alert")
			if err := s.Execute(ctx, sellerActor(), cmd); err != nil {
				t.Fatal(err)
			}
			if err := s.Execute(ctx, sellerActor(), cmd); err != nil {
				t.Fatal(err)
			}
			w, _ := repo.Snapshot(ctx)
			if len(w.Commerce.Messages) != len(tc.want) {
				t.Fatalf("expected %d, got %d", len(tc.want), len(w.Commerce.Messages))
			}
			for i, m := range w.Commerce.Messages {
				if m.Event != tc.want[i] || !strings.Contains(m.Text, "پیشنهاد در انتظار بررسی است") ||
					(m.Event == backoffice.BaleDiscountOutlier) != (m.Recipient == "-2") {
					t.Fatal("wrong pricing route")
				}
			}
		})
	}
}
