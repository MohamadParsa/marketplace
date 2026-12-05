package bootstrap_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
)

func TestBaleSettingsHTTPExposeTokenOnlyInAdminEditor(t *testing.T) {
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
	for _, path := range []string{"/storefront/commerce/config", "/storefront/home"} {
		raw := commerceHTTP(t, h, "", "", "GET", path, nil, "", 200)
		if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "encrypted_token") {
			t.Fatal("public integration secret")
		}
	}
	workspace := commerceHTTP(t, h, admin, "", "GET", "/backoffice/workspace", nil, "", 200)
	if strings.Contains(string(workspace), secret) || strings.Contains(string(workspace), "encrypted_token") {
		t.Fatal("ordinary admin workspace exposed token")
	}
	commerceHTTP(t, h, "", "", "GET", "/backoffice/integrations", nil, "", 401)
	viewer := login(t, h, "09000000005")
	commerceHTTP(t, h, viewer, "", "GET", "/backoffice/integrations", nil, "", 403)
	request := httptest.NewRequest(http.MethodGet, "/backoffice/integrations", nil)
	request.Header.Set("Authorization", "Bearer "+admin)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	view := readJSON[backoffice.IntegrationSettingsEditorView](t, response.Body.Bytes())
	if response.Code != 200 || response.Header().Get("Cache-Control") != "private, no-store" ||
		view.BaleToken != secret || view.CredentialReadError || !view.Bale.TokenConfigured {
		t.Fatal("expected a readable, non-cacheable token only in the authorized editor")
	}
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
	view := readJSON[backoffice.IntegrationSettingsEditorView](t, v)
	if !view.Bale.TokenConfigured || view.BaleToken != secret || view.CredentialReadError {
		t.Fatal("authorized editor did not recover the encrypted token after restart")
	}
}
