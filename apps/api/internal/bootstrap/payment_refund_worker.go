package bootstrap

import (
	"context"
	"log/slog"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"go.uber.org/fx"
)

func registerPaymentRefundWorker(lifecycle fx.Lifecycle, service *backoffice.Service) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lifecycle.Append(fx.Hook{OnStart: func(context.Context) error {
		go func() {
			defer close(done)
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			cursor := ""
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					run, stop := context.WithTimeout(ctx, 35*time.Second)
					next, err := service.RunPaymentRefundInquiry(run, cursor)
					stop()
					cursor = next
					if err != nil && ctx.Err() == nil {
						slog.Warn("payment refund inquiry did not complete")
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
