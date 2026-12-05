package bootstrap_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestAddressMapRuntimeSettingsHTTP(t *testing.T) {
	const adminPath = "/backoffice/integrations/address-map"
	const customerPath = "/storefront/account/address-map"
	const webKey, serviceKey = "fixture-Web-Key", "fixture-Private-Service-Key"
	cfg := config.Config{
		Environment:       "test",
		PaymentGatewayKey: base64.StdEncoding.EncodeToString(make([]byte, 32)),
	}
	repo := backofficememory.New(commerceSeed())
	handler := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	admin := login(t, handler, "09000000001")
	customer := loginAt(t, handler, "storefront", "09000000003")["token"].(string)
	call := func(handler http.Handler, token, method, path string, input any, key string, status int) string {
		t.Helper()
		return string(commerceHTTP(t, handler, token, "", method, path, input, key, status))
	}
	for _, path := range []string{adminPath, customerPath} {
		call(handler, "", "GET", path, nil, "", 401)
	}
	call(handler, customer, "GET", adminPath, nil, "", 401)
	viewer := login(t, handler, "09000000005")
	call(handler, viewer, "GET", adminPath, nil, "", 403)
	if initial := call(handler, customer, "GET", customerPath, nil, "", 200); !strings.Contains(initial, `"enabled":false`) {
		t.Fatal("address map must start disabled without keys")
	}
	in := map[string]any{"version": 0, "enabled": true, "daily_limit": 17, "web_key": webKey, "service_key": serviceKey}
	saved := call(handler, admin, "POST", adminPath, in, "configure-address-map", 200)
	if saved != call(handler, admin, "POST", adminPath, in, "configure-address-map", 200) {
		t.Fatal("idempotent save returned a different result")
	}
	call(handler, admin, "POST", adminPath, in, "stale-address-map-save", 409)
	view := call(handler, admin, "GET", adminPath, nil, "", 200)
	if !strings.Contains(view, `"web_key":"`+webKey+`"`) || !strings.Contains(view, `"service_key":"`+serviceKey+`"`) {
		t.Fatal("authorized editor did not return both exact saved keys")
	}
	cfg.NeshanWebKey, cfg.NeshanServiceKey, cfg.AddressMapDailyLimit = "env-web", "env-api", 99
	handler = bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	customer = loginAt(t, handler, "storefront", "09000000003")["token"].(string)
	admin = login(t, handler, "09000000001")
	public := call(handler, customer, "GET", customerPath, nil, "", 200)
	if !strings.Contains(view, `"daily_limit":17`) || !strings.Contains(public, `"web_key":"`+webKey+`"`) {
		t.Fatal("saved settings did not survive service restart")
	}
	snapshot, err := repo.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := json.Marshal(snapshot.Commerce)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{saved, string(persisted)} {
		if strings.Contains(value, webKey) || strings.Contains(value, serviceKey) {
			t.Fatal("raw keys escaped the settings write")
		}
	}
	if strings.Contains(public, serviceKey) || strings.Contains(public, "env-api") {
		t.Fatal("private key escaped customer response")
	}
	keep := map[string]any{"version": 1, "enabled": true, "daily_limit": 7}
	call(handler, admin, "POST", adminPath, keep, "keep-address-map-keys", 200)
	public = call(handler, customer, "GET", customerPath, nil, "", 200)
	if !strings.Contains(public, webKey) {
		t.Fatal("blank input removed existing keys")
	}
	clear := map[string]any{"version": 2, "enabled": true, "daily_limit": 7, "clear_service_key": true}
	call(handler, admin, "POST", adminPath, clear, "reject-map-without-service-key", 400)
	clear["enabled"] = false
	updated := call(handler, admin, "POST", adminPath, clear, "clear-address-map-key", 200)
	public = call(handler, customer, "GET", customerPath, nil, "", 200)
	if !strings.Contains(updated, `"service_key_source":"missing"`) || !strings.Contains(public, `"enabled":false`) || strings.Contains(public, webKey) {
		t.Fatal("explicit clear fell back to the environment or exposed the disabled map key")
	}
	call(handler, customer, "POST", customerPath+"/reverse", map[string]any{"latitude": 35, "longitude": 51}, "", 503)
}
