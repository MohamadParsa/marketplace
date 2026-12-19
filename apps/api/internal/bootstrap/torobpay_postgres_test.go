package bootstrap_test

import (
	"context"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestTorobPaySeedsPostgresOnce(t *testing.T) {
	for _, local := range []bool{false, true} {
		name, callback, environment := "production", "https://store.example.test", "production"
		if local {
			name, callback, environment = "local", "http://localhost:5197", "sandbox"
		}
		t.Run(name, func(t *testing.T) {
			repo, pool := cachePostgres(t)
			ctx := context.Background()
			service := backoffice.NewService(repo, &authmemory.Clock{}, &authmemory.Random{})
			if err := service.ConfigureGatewayCallbackBase(callback, local); err != nil {
				t.Fatal(err)
			}
			if err := service.ConfigureGatewaySettingsKey(gatewaySettingsConfig().PaymentGatewayKey); err != nil {
				t.Fatal(err)
			}
			workspaceSize := func() int64 {
				t.Helper()
				var size int64
				if err := pool.QueryRow(ctx, "SELECT pg_total_relation_size('review_workspace_storage')").Scan(&size); err != nil {
					t.Fatal(err)
				}
				return size
			}
			rowVersion := func() string {
				t.Helper()
				var version string
				if err := pool.QueryRow(ctx, "SELECT xmin::text FROM review_workspace_storage WHERE singleton").Scan(&version); err != nil {
					t.Fatal(err)
				}
				return version
			}
			credentials := map[string]string{
				"client_id": "sample-client", "client_secret": "fixture-secret", "username": "sample-user", "api_password": "fixture-password",
			}
			before := workspaceSize()
			if err := service.PrepareTorobPay(ctx, true, credentials); err != nil {
				t.Fatal(err)
			}
			w, err := repo.Snapshot(ctx)
			if err != nil || w.Commerce == nil || len(w.Commerce.GatewaySettings) != 1 {
				t.Fatal("TorobPay default was not persisted", err)
			}
			g := w.Commerce.GatewaySettings[0]
			if g.Provider != "torobpay" || g.Active != local || g.Values["environment"] != environment || g.Min != 200_000 || g.Max != 1_000_000_000 {
				t.Fatal("incorrect TorobPay defaults")
			}
			if local && g.EncryptedCredentials != "" || !local && (len(g.CredentialNames) != 4 ||
				g.EncryptedCredentials == "" || strings.Contains(g.EncryptedCredentials, credentials["client_secret"])) {
				t.Fatal("incorrect TorobPay credential provisioning")
			}
			v := rowVersion()
			if err := service.PrepareTorobPay(ctx, false, nil); err != nil {
				t.Fatal(err)
			}
			if rowVersion() != v {
				t.Fatal("startup rewrote the workspace with no change")
			}
			t.Logf("isolated workspace storage before and after seed: %d → %d bytes", before, workspaceSize())
		})
	}
}
