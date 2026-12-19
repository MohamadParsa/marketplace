package backoffice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestSMSSettingsOverrideEnvironmentAndKeepCredentialsPrivate(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	configureGatewayKey(t, h)
	h.s.ConfigureSMS(backoffice.SMSRuntime{APIKey: "env-fixture-key", TemplateID: 31})
	legacy, err := h.s.ReadSMSSettings(ctx, h.admin)
	if err != nil || legacy.FromPanel || legacy.APIKey != "env-fixture-key" || legacy.OTPParameter != "CODE" || !legacy.OTPConfigured || legacy.OrdersConfigured {
		t.Fatal("invalid environment fallback", err)
	}
	for _, user := range []identity.User{h.buyer, h.ops} {
		if _, err := h.s.ReadSMSSettings(ctx, user); !errors.Is(err, backoffice.ErrForbidden) {
			t.Fatal("credential editor permission", err)
		}
	}
	in := backoffice.SMSSettingsInput{
		TemplateID: "۴۰", OTPParameter: "LOGIN_CODE", TransactionalLine: "۳۰۰۰۲۱۰۰۰۰۰۱",
	}
	saved, err := h.s.SaveSMSSettings(ctx, h.admin, in, "sms-first")
	if err != nil || strings.Contains(string(saved), "env-fixture-key") || strings.Contains(string(saved), "\"api_key\"") {
		t.Fatal("save response exposed a key or failed", err)
	}
	current, err := h.s.ReadSMSRuntime(ctx)
	if err != nil || current.APIKey != "env-fixture-key" || current.TemplateID != 40 || current.OTPParameter != "LOGIN_CODE" || current.TransactionalLine != 300021000001 {
		t.Fatal("runtime did not pick up the saved settings", err)
	}
	w, err := h.repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	stored := w.Commerce.Integrations.SMS
	if stored.Version != 1 || stored.EncryptedAPIKey == "" || strings.Contains(stored.EncryptedAPIKey, "env-fixture-key") {
		t.Fatal("credential not encrypted at rest")
	}
	if _, err = h.s.SaveSMSSettings(ctx, h.admin, in, "sms-first"); err != nil {
		t.Fatal("matching retry", err)
	}
	if _, err = h.s.SaveSMSSettings(ctx, h.admin, in, "sms-stale"); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatal("stale editor could write", err)
	}
	in.Version, in.APIKey, in.TransactionalLine = 1, "next-fixture-key", ""
	if _, err = h.s.SaveSMSSettings(ctx, h.ops, in, "sms-forbidden"); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("non-admin could write", err)
	}
	if _, err = h.s.SaveSMSSettings(ctx, h.admin, in, "sms-next"); err != nil {
		t.Fatal(err)
	}
	editor, err := h.s.ReadSMSSettings(ctx, h.admin)
	if err != nil || editor.APIKey != "next-fixture-key" || !editor.OTPConfigured || editor.OrdersConfigured || !editor.FromPanel || editor.Version != 2 {
		t.Fatal("key replacement or order settings are incorrect", err)
	}
}
