package bootstrap_test

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestCartStorageWaitsForReleaseCutover(t *testing.T) {
	all := os.DirFS(filepath.Join("..", "..", "..", "..", "db", "migrations"))
	up, err := fs.Glob(all, "*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	predeploy := fstest.MapFS{}
	for _, file := range up {
		if !strings.HasPrefix(file, "000014-") {
			data, err := fs.ReadFile(all, file)
			if err != nil {
				t.Fatal(err)
			}
			predeploy[file] = &fstest.MapFile{Data: data}
		}
	}
	repo, db := cachePostgres(t, predeploy)
	ctx := context.Background()
	cart := commerce.Cart{ID: "rollout-cart", GuestHash: "rollout-guest", Version: 1}
	if ok, err := repo.InsertGuestCart(ctx, cart); ok || err != nil {
		t.Fatalf("dedicated storage before cutover: %t %v", ok, err)
	}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		if w.Commerce == nil {
			w.Commerce = &commerce.State{Settings: commerce.DefaultSettings()}
		}
		w.Commerce.Carts = append(w.Commerce.Carts, cart)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, migrated := range []bool{false, true} {
		if migrated {
			if err := reviewpostgres.Migrate(ctx, db, all); err != nil {
				t.Fatal(err)
			}
		}
		if id, err := repo.FindBehaviorCart(ctx, cart.GuestHash); id != cart.ID || err != nil {
			t.Fatalf("migrated=%t: existing cart missing: %q %v", migrated, id, err)
		}
		if _, active, err := repo.CartSnapshot(ctx, backoffice.CartSelection{GuestHash: cart.GuestHash}); active != migrated || err != nil {
			t.Fatalf("migrated=%t: cart storage state incorrectly reported: %t %v", migrated, active, err)
		}
	}
}

func TestProductionBackofficeOTPDoesNotSimulateMissingSMSSettings(t *testing.T) {
	handler := bootstrap.NewHTTPHandler(config.Config{Environment: "production"})
	request := httptest.NewRequest(http.MethodPost, "/backoffice/auth/request-otp", strings.NewReader(`{"phone":"09000000001"}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || strings.Contains(response.Body.String(), "test_code") {
		t.Fatalf("unexpected production OTP response status %d, contains test code: %t", response.Code, strings.Contains(response.Body.String(), "test_code"))
	}
}
