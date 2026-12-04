package backoffice_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestPrepareProductionZibalPreservesOperatorActivation(t *testing.T) {
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	if err := h.s.ConfigureGatewayCallbackBase("https://checkout.example.test", false); err != nil {
		t.Fatal(err)
	}
	for _, merchant := range []string{"zibal", "in valid"} {
		if err := h.s.PrepareProductionZibal(ctx, merchant); err == nil {
			t.Fatal("invalid live merchant accepted")
		}
	}
	sandbox, err := h.s.SaveGatewaySettings(ctx, h.admin, backoffice.GatewaySettingsInput{
		Provider: "zibal", Name: "درگاه آزمون", MinToman: "100", Active: true, AllCategories: true,
		ShippingMethodIDs: []string{"post"},
	}, h.key())
	original := decodeCommerce[backoffice.GatewaySettingsView](t, sandbox, err)
	if original.ExecutionReady {
		t.Fatal("sandbox was available in production")
	}
	const merchant = "fixture-live-merchant"
	if err := h.s.PrepareProductionZibal(ctx, merchant); err != nil {
		t.Fatal(err)
	}
	read := func() backoffice.GatewaySettingsView {
		t.Helper()
		directory, err := h.s.ReadGatewaySettings(ctx, h.admin)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range directory.Items {
			if g.Provider == "zibal" {
				return g
			}
		}
		t.Fatal("missing Zibal")
		return backoffice.GatewaySettingsView{}
	}
	saved := read()
	if saved.Active || saved.ExecutionReady || saved.Values["environment"] != "production" ||
		saved.ID != original.ID || len(saved.ConfiguredCredentials) != 1 || saved.ConfiguredCredentials[0] != "merchant_id" ||
		len(saved.ShippingMethodIDs) != 1 || saved.ShippingMethodIDs[0] != "post" {
		t.Fatal("did not prepare an inactive production gateway and preserve its order settings")
	}
	update := saved.GatewaySettingsInput
	update.Active = true
	raw, err := h.s.SaveGatewaySettings(ctx, h.admin, update, h.key())
	enabled := decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	if !enabled.ExecutionReady || strings.Contains(string(raw), merchant) {
		t.Fatal("activation required new credentials or returned a secret")
	}
	before, err := h.repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.s.PrepareProductionZibal(ctx, "another-fixture"); err != nil {
		t.Fatal(err)
	}
	after, err := h.repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	encrypted := after.Commerce.GatewaySettings[0].EncryptedCredentials
	if actual := read(); !actual.Active || actual.Version != enabled.Version || encrypted == "" || encrypted != before.Commerce.GatewaySettings[0].EncryptedCredentials {
		t.Fatal("restart rewrote enabled gateway settings")
	}
}

func TestPrepareProductionZibalCreatesMissingGateway(t *testing.T) {
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	if err := h.s.ConfigureGatewayCallbackBase("https://checkout.example.test", false); err != nil {
		t.Fatal(err)
	}
	if err := h.s.PrepareProductionZibal(ctx, "fixture-live-merchant"); err != nil {
		t.Fatal(err)
	}
	w, err := h.repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Commerce.GatewaySettings) != 1 {
		t.Fatal("expected one persisted gateway")
	}
	g := w.Commerce.GatewaySettings[0]
	if g.Active || g.AllowWalletTopup || !g.AllCategories || g.Values["environment"] != "production" || g.EncryptedCredentials == "" {
		t.Fatal("missing defaults on new gateway")
	}
}
