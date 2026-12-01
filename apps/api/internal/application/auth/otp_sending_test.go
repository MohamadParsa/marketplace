package auth_test

import (
	"context"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"sync/atomic"
	"testing"
	"time"
)

type otpSendFunc func(context.Context, identity.Surface, string, string) error

func (f otpSendFunc) Send(c context.Context, s identity.Surface, p, k string) error {
	return f(c, s, p, k)
}
func TestSlowOTPDoesNotHoldGlobalAuthLockOrBypassCooldown(t *testing.T) {
	store := authmemory.NewStore([]identity.User{{ID: "one", Phone: "09000000001", Surface: identity.SurfaceBackoffice, Active: true}, {ID: "two", Phone: "09000000002", Surface: identity.SurfaceBackoffice, Active: true}})
	entered, release := make(chan struct{}), make(chan struct{})
	var sends atomic.Int32
	sender := otpSendFunc(func(ctx context.Context, _ identity.Surface, p, k string) error {
		if p == "09000000001" {
			sends.Add(1)
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	svc := auth.NewService(store, store, store, sender, authmemory.Clock{}, authmemory.Random{})
	first := make(chan error, 1)
	go func() {
		_, e := svc.RequestOTP(context.Background(), identity.SurfaceBackoffice, "09000000001")
		first <- e
	}()
	<-entered
	done := make(chan error, 1)
	go func() {
		_, e := svc.RequestOTP(context.Background(), identity.SurfaceBackoffice, "09000000002")
		done <- e
	}()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("independent account blocked")
	}
	if _, e := svc.RequestOTP(context.Background(), identity.SurfaceBackoffice, "09000000001"); e != identity.ErrResendSoon {
		t.Fatal("cooldown bypass", e)
	}
	close(release)
	if e := <-first; e != nil || sends.Load() != 1 {
		t.Fatal(e, sends.Load())
	}
}
