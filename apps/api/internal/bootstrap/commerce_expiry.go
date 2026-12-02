package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"go.uber.org/fx"
)

func registerCommerceExpiry(lifecycle fx.Lifecycle, service *backoffice.Service) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lifecycle.Append(fx.Hook{OnStart: func(context.Context) error {
		go func() {
			defer close(done)
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					task, stop := context.WithTimeout(ctx, 10*time.Second)
					err := service.ReleaseExpiredCommerce(task)
					stop()
					if err != nil && ctx.Err() == nil {
						slog.Warn("commerce expiry check failed")
					}
				}
			}
		}()
		return nil
	}, OnStop: func(stop context.Context) error {
		cancel()
		select {
		case <-done:
			return nil
		case <-stop.Done():
			return stop.Err()
		}
	}})
}
