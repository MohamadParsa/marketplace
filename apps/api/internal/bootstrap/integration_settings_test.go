package bootstrap_test

import (
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"strings"
	"testing"
)

func TestBaleSettingsHTTPAreAdminOnlyAndNeverLeakToken(t *testing.T) {
	repo := backofficememory.New(commerceSeed())
	h := bootstrap.NewHTTPHandlerWithRepository(gatewaySettingsConfig(), repo)
	admin := login(t, h, "09000000001")
	secret := "12345:fixture_secret_for_HTTP"
	in := backoffice.IntegrationSettingsInput{Bale: &backoffice.BaleSettingsInput{Token: secret, ChatID: "-100", Enabled: true, BackofficeURL: "https://panel.example.test", Events: []string{"order.paid"}}}
	saved := commerceHTTP(t, h, admin, "", "POST", "/backoffice/integrations", in, "integration-once", 200)
	if strings.Contains(string(saved), secret) {
		t.Fatal("response secret")
	}
	state, _ := repo.Snapshot(context.Background())
	if state.Commerce.Integrations.Bale.EncryptedToken == "" {
		t.Fatal("not saved")
	}
	for _, path := range []string{"/storefront/commerce/config", "/storefront/home", "/backoffice/workspace"} {
		expected := 200
		if path == "/backoffice/workspace" {
			continue
		}
		raw := commerceHTTP(t, h, "", "", "GET", path, nil, "", expected)
		if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "encrypted_token") {
			t.Fatal("public integration secret")
		}
	}
	commerceHTTP(t, h, "", "", "GET", "/backoffice/integrations", nil, "", 401)
}

func TestBaleSettingsPostgresRestartKeepsEncryptedToken(t *testing.T) {
	repo, db := cachePostgres(t)
	ctx := context.Background()
	if e := repo.Update(ctx, func(w *backoffice.Workspace) error { *w = commerceSeed(); return nil }); e != nil {
		t.Fatal(e)
	}
	cfg := gatewaySettingsConfig()
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	a := login(t, h, "09000000001")
	secret := "12345:fixture_secret_for_restart"
	input := backoffice.IntegrationSettingsInput{Bale: &backoffice.BaleSettingsInput{Token: secret, ChatID: "-100", BackofficeURL: "https://panel.example.test", Events: []string{"order.paid"}}}
	commerceHTTP(t, h, a, "", "POST", "/backoffice/integrations", input, "save-before-restart", 200)
	fresh, e := reviewpostgres.New(ctx, db, backoffice.Workspace{})
	if e != nil {
		t.Fatal(e)
	}
	state, e := fresh.Snapshot(ctx)
	raw, _ := json.Marshal(state)
	if e != nil || strings.Contains(string(raw), secret) || state.Commerce.Integrations.Bale.EncryptedToken == "" {
		t.Fatal("secret persistence", e)
	}
	again := bootstrap.NewHTTPHandlerWithRepository(cfg, fresh)
	a = login(t, again, "09000000001")
	v := commerceHTTP(t, again, a, "", "GET", "/backoffice/integrations", nil, "", 200)
	if !strings.Contains(string(v), "token_configured") || strings.Contains(string(v), secret) {
		t.Fatal("restart view")
	}
}
