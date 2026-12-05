package backoffice_test

import (
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"strings"
	"testing"
)

func TestBaleSettingsPrivateEncryptedVersionedAndEvents(t *testing.T) {
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	initial, e := h.s.ReadIntegrationSettings(ctx, h.admin)
	if e != nil || initial.Bale.Enabled {
		t.Fatal(initial, e)
	}
	secret := "12345:fixture_Bale_Secret_Only"
	input := backoffice.IntegrationSettingsInput{Bale: &backoffice.BaleSettingsInput{Enabled: true, ChatID: "-12345", BackofficeURL: "https://panel.example.test", Token: secret, Events: []string{"order.accepted", "order.paid"}}}
	raw, e := h.s.SaveIntegrationSettings(ctx, h.admin, input, h.key())
	saved := decodeCommerce[backoffice.IntegrationSettingsView](t, raw, e)
	if !saved.Bale.TokenConfigured || strings.Contains(string(raw), secret) {
		t.Fatal("secret response")
	}
	editor, e := h.s.ReadIntegrationSettings(ctx, h.admin)
	if e != nil || editor.CredentialReadError || editor.BaleToken != secret {
		t.Fatal("Bale editor must show the exact saved token", e)
	}
	w, _ := h.repo.Snapshot(ctx)
	blob, _ := json.Marshal(w)
	if strings.Contains(string(blob), secret) || w.Commerce.Integrations.Bale.EncryptedToken == "" {
		t.Fatal("plaintext token")
	}
	if _, e := h.s.ReadIntegrationSettings(ctx, h.ops); e != backoffice.ErrForbidden {
		t.Fatal("nonadmin read")
	}
	if _, e := h.s.SaveIntegrationSettings(ctx, h.ops, input, h.key()); e != backoffice.ErrForbidden {
		t.Fatal("nonadmin write")
	}
	h.add(t, h.buyer, "offer1", 1)
	p := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	w, _ = h.repo.Snapshot(ctx)
	var message commerce.Message
	count := 0
	for _, m := range w.Commerce.Messages {
		if m.Channel == "bale" {
			message = m
			count++
			if !strings.Contains(m.Text, "panel.example.test/orders/") || strings.Contains(m.Text, w.Users[0].Phone) {
				t.Fatal("payload privacy/link")
			}
		}
	}
	if count != 1 {
		t.Fatal("missing placed event", count)
	}
	if token, ok, e := h.s.BaleMessageCredentials(ctx, message); e != nil || !ok || token != secret {
		t.Fatal("worker token", ok, e)
	}
	h.approve(t, h.deposit(t, h.buyer, p.ID, "card-transfer", "150000", "BALE-FUNDING"))
	w, _ = h.repo.Snapshot(ctx)
	for _, m := range w.Commerce.Messages {
		if m.Event == "order.paid" {
			t.Fatal("funding created paid event")
		}
	}
	input.Version = saved.Version
	input.Bale.Token = ""
	input.Bale.Enabled = false
	raw, e = h.s.SaveIntegrationSettings(ctx, h.admin, input, h.key())
	next := decodeCommerce[backoffice.IntegrationSettingsView](t, raw, e)
	if !next.Bale.TokenConfigured {
		t.Fatal("blank erased token")
	}
	if _, ok, e := h.s.BaleMessageCredentials(ctx, message); ok || e != nil {
		t.Fatal("disabled destination sends")
	}
	if _, e := h.s.SaveIntegrationSettings(ctx, h.admin, input, h.key()); e != backoffice.ErrConflict {
		t.Fatal("stale config overwrote")
	}
}
func TestBaleSettingsRejectUnsafeOrIncompleteConfiguration(t *testing.T) {
	h := newCommerceHarness(t)
	configureGatewayKey(t, h)
	ctx := context.Background()
	for _, input := range []backoffice.BaleSettingsInput{{Enabled: true}, {ChatID: "https://evil.invalid"}, {BackofficeURL: "https://user:password@panel.example.test"}, {Events: []string{"otp.send"}}, {Token: "not-a-bot-token"}} {
		if _, e := h.s.SaveIntegrationSettings(ctx, h.admin, backoffice.IntegrationSettingsInput{Bale: &input}, h.key()); e == nil {
			t.Fatal("invalid settings accepted")
		}
	}
	w, _ := h.repo.Snapshot(ctx)
	if w.Commerce.Integrations != nil {
		t.Fatal("invalid config wrote data")
	}
}
