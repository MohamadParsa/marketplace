package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"go.uber.org/fx"
)

func registerProductAlerts(lc fx.Lifecycle, s *backoffice.Service) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{OnStart: func(context.Context) error {
		go func() {
			defer close(done)
			tick := time.NewTicker(15 * time.Second)
			defer tick.Stop()
			for {
				run, stop := context.WithTimeout(ctx, 60*time.Second)
				err := s.RunProductAlertsOnce(run)
				stop()
				if err != nil && ctx.Err() == nil {
					slog.Warn("product alerts worker failed")
				}
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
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
