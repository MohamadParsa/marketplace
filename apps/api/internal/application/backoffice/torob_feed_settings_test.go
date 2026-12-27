package backoffice_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestTorobFeedSettingsRotation(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	initial, err := h.s.ReadTorobFeedSettings(ctx, h.admin)
	if err != nil || initial.Version != 0 || !strings.HasPrefix(initial.PublicKey, "-----BEGIN PUBLIC KEY-----") {
		t.Fatal(initial, err)
	}
	if _, err := h.s.ReadTorobFeedSettings(ctx, h.ops); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("non-admin read returned %v", err)
	}
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	replacement := strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
	input := commerce.TorobFeedSettings{Version: initial.Version, PublicKey: replacement}
	if _, err := h.s.SaveTorobFeedSettings(ctx, h.ops, input, h.key()); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatalf("non-admin update returned %v", err)
	}
	for _, invalid := range []string{"", "some-token", replacement + "\n" + replacement} {
		if _, err := h.s.SaveTorobFeedSettings(ctx, h.admin, commerce.TorobFeedSettings{PublicKey: invalid}, h.key()); !errors.Is(err, backoffice.ErrInvalid) {
			t.Fatalf("invalid key update returned %v", err)
		}
	}
	raw, err := h.s.SaveTorobFeedSettings(ctx, h.admin, input, h.key())
	saved := decodeCommerce[commerce.TorobFeedSettings](t, raw, err)
	if saved.Version != 1 || saved.PublicKey != replacement {
		t.Fatal(saved)
	}
	actual, err := h.s.TorobFeedVerificationKey(ctx)
	if err != nil || !bytes.Equal(actual, public) {
		t.Fatalf("rotated key was not used: %v", err)
	}
	if _, err := h.s.SaveTorobFeedSettings(ctx, h.admin, input, h.key()); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatalf("stale update returned %v", err)
	}
}
