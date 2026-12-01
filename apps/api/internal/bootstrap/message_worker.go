package bootstrap

import (
	"context"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/smsir"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"go.uber.org/fx"
	"log/slog"
	"time"
)

func registerMessageWorker(lifecycle fx.Lifecycle, s *backoffice.Service, cfg config.Config) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	sender := &smsir.MessageSender{APIKey: cfg.SMSIRAPIKey, Line: cfg.SMSIRTransactionalLine}
	lifecycle.Append(fx.Hook{OnStart: func(context.Context) error {
		go func() {
			defer close(done)
			tick := time.NewTicker(5 * time.Second)
			defer tick.Stop()
			for {
				run, stop := context.WithTimeout(ctx, 45*time.Second)
				_, e := s.RunMessageWorkerOnce(run, sender)
				stop()
				if e != nil && ctx.Err() == nil {
					slog.Warn("message worker run failed")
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
