package backoffice_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestGatewayCurrencyDefaultsAndRetiredRateCompatibility(t *testing.T) {
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	dir, err := h.s.ReadGatewaySettings(ctx, h.admin)
	if err != nil {
		t.Fatal(err)
	}
	if dir.Items[0].Values["currency"] != "IRR" || dir.Items[0].Values["exchange_rate"] != "" {
		t.Fatal("new defaults", dir.Items[0].Values)
	}
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Commerce.GatewaySettings = []commerce.GatewaySettings{{ID: "legacy", Version: 1, Provider: "zibal", Name: "قدیمی", AllCategories: true, Values: map[string]string{"currency": "IRR", "exchange_rate": "10.25"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := h.repo.Snapshot(ctx)
	dir, err = h.s.ReadGatewaySettings(ctx, h.admin)
	if err != nil || dir.Items[0].Values["currency"] != "IRR" || dir.Items[0].Values["exchange_rate"] != "" {
		t.Fatal("legacy currency changed", err)
	}
	afterRead, _ := h.repo.Snapshot(ctx)
	if !reflect.DeepEqual(before.Commerce, afterRead.Commerce) {
		t.Fatal("read mutated state")
	}
	in := dir.Items[0].GatewaySettingsInput
	in.Values["exchange_rate"] = "۱۰.۲۵۰۰۰۰"
	in.Active, in.AllowWalletTopup = true, true
	raw, err := h.s.SaveGatewaySettings(ctx, h.admin, in, h.key())
	saved := decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	if saved.Values["exchange_rate"] != "" || !saved.Active || !saved.AllowWalletTopup {
		t.Fatal("retired rate exposed or switches not saved")
	}
	edit := saved.GatewaySettingsInput
	edit.Values = map[string]string{"currency": "IRR"} // currency is the only conversion setting
	raw, err = h.s.SaveGatewaySettings(ctx, h.admin, edit, h.key())
	updated := decodeCommerce[backoffice.GatewaySettingsView](t, raw, err)
	if updated.Values["currency"] != "IRR" || updated.Values["exchange_rate"] != "" {
		t.Fatal("unexpected conversion setting")
	}
	after, _ := h.repo.Snapshot(ctx)
	if _, exists := after.Commerce.GatewaySettings[0].Values["exchange_rate"]; exists {
		t.Fatal("retired rate persisted")
	}
	if !reflect.DeepEqual(before.Commerce.Entries, after.Commerce.Entries) || !reflect.DeepEqual(before.Commerce.Settings.Methods, after.Commerce.Settings.Methods) {
		t.Fatal("settings changed money/public methods")
	}
}

func TestInvalidGatewayCurrencyDoesNotMutateState(t *testing.T) {
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	for _, tc := range []struct{ field, value string }{
		{"currency", "USD"}, {"currency", "IRT"}, {"currency", ""},
	} {
		in := gatewayDraft()
		in.Values = map[string]string{tc.field: tc.value}
		before, _ := h.repo.Snapshot(ctx)
		_, err := h.s.SaveGatewaySettings(ctx, h.admin, in, h.key())
		var fieldErr *backoffice.GatewayFieldError
		if !errors.As(err, &fieldErr) || fieldErr.Fields["values."+tc.field] == "" {
			t.Fatalf("%+v: %v", tc, err)
		}
		after, _ := h.repo.Snapshot(ctx)
		if !reflect.DeepEqual(before.Commerce, after.Commerce) {
			t.Fatal("invalid currency mutated state")
		}
	}
}

func TestGatewayProviderSchemaHasNoRate(t *testing.T) {
	for _, provider := range backoffice.GatewayProviders() {
		for _, field := range provider.Fields {
			if field.Key == "exchange_rate" {
				t.Fatal("rate remains editable")
			}
		}
	}
}
