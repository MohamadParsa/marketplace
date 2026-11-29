package auth_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestStaffRoutingUsesAllowedSurfaceWithoutAuthenticating(t *testing.T) {
	for _, tc := range []struct {
		name            string
		users           []identity.User
		preferred, want identity.Surface
	}{
		{"seller-only", []identity.User{{Surface: identity.SurfaceSeller, Active: true}}, identity.SurfaceBackoffice, identity.SurfaceSeller},
		{"backoffice-only", []identity.User{{Surface: identity.SurfaceBackoffice, Active: true}}, identity.SurfaceSeller, identity.SurfaceBackoffice},
		{"both-seller-selected", []identity.User{{Surface: identity.SurfaceBackoffice, Active: true}, {Surface: identity.SurfaceSeller, Active: true}}, identity.SurfaceSeller, identity.SurfaceSeller},
		{"both-backoffice-selected", []identity.User{{Surface: identity.SurfaceBackoffice, Active: true}, {Surface: identity.SurfaceSeller, Active: true}}, identity.SurfaceBackoffice, identity.SurfaceBackoffice},
		{"inactive", []identity.User{{Surface: identity.SurfaceSeller}}, identity.SurfaceBackoffice, identity.SurfaceBackoffice},
		{"customer-only", []identity.User{{Surface: identity.SurfaceCustomer, Active: true}}, identity.SurfaceSeller, identity.SurfaceSeller},
		{"unknown", nil, identity.SurfaceBackoffice, identity.SurfaceBackoffice},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := range tc.users {
				tc.users[i].ID = "same-user"
				tc.users[i].Phone = "09120000701"
			}
			store := authmemory.NewStore(tc.users)
			notifier := authmemory.NewNotifier()
			service := auth.NewService(store, store, store, notifier, &clock{at: time.Now()}, authmemory.Random{})
			got, err := service.ResolveStaffSurface(context.Background(), tc.preferred, "۰۹۱۲۰۰۰۰۷۰۱", "127.0.0.1")
			if err != nil || got != tc.want {
				t.Fatalf("surface=%s err=%v", got, err)
			}
			for _, surface := range []identity.Surface{identity.SurfaceBackoffice, identity.SurfaceSeller} {
				if _, sent := notifier.Code(surface, "09120000701"); sent {
					t.Fatal("routing sent an OTP")
				}
			}
			if _, err := service.Authenticate(context.Background(), "", got); err == nil {
				t.Fatal("routing authenticated a session")
			}
		})
	}
}

func TestStaffRoutingLimitSharedAcrossSurfacesAndNormalizedPhones(t *testing.T) {
	service, _, clk := setup()
	var success atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			surface, phone := identity.SurfaceSeller, "09000000001"
			if i%2 == 0 {
				surface, phone = identity.SurfaceBackoffice, "۰۹۰۰۰۰۰۰۰۰۱"
			}
			if _, err := service.ResolveStaffSurface(context.Background(), surface, phone, fmt.Sprint(i)); err == nil {
				success.Add(1)
			} else if !errors.Is(err, identity.ErrRateLimit) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if success.Load() != 10 {
		t.Fatalf("successful lookups=%d", success.Load())
	}
	// A routing limit never consumes OTP or password budgets.
	if _, err := service.RequestOTP(context.Background(), identity.SurfaceBackoffice, "09000000001"); err != nil {
		t.Fatal(err)
	}
	clk.at = clk.at.Add(time.Minute)
	if _, err := service.ResolveStaffSurface(context.Background(), identity.SurfaceBackoffice, "09000000001", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
}

func TestStaffRoutingPeerLimit(t *testing.T) {
	service, _, _ := setup()
	for i := 0; i <= 120; i++ {
		_, err := service.ResolveStaffSurface(context.Background(), identity.SurfaceBackoffice, fmt.Sprintf("09%09d", i), "shared-peer")
		if i < 120 && err != nil || i == 120 && !errors.Is(err, identity.ErrRateLimit) {
			t.Fatalf("request=%d err=%v", i, err)
		}
	}
}

func TestStaffRoutingCapacityDoesNotBlockExistingPairs(t *testing.T) {
	service, _, _ := setup()
	for i := 0; i < 5000; i++ {
		if _, err := service.ResolveStaffSurface(context.Background(), identity.SurfaceBackoffice, fmt.Sprintf("09%09d", i), fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.ResolveStaffSurface(context.Background(), identity.SurfaceBackoffice, "09111111111", "new-peer"); !errors.Is(err, identity.ErrRateLimit) {
		t.Fatalf("capacity: %v", err)
	}
	if _, err := service.ResolveStaffSurface(context.Background(), identity.SurfaceBackoffice, "09000000000", "0"); err != nil {
		t.Fatalf("existing pair blocked: %v", err)
	}
}
