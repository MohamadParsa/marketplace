package bootstrap

import (
	"context"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/bale"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/smsir"
	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"go.uber.org/fx"
	"log/slog"
	"time"
)

type runtimeOTPNotifier struct {
	service *backoffice.Service
	preview auth.OTPNotifier
}

func (n *runtimeOTPNotifier) Send(ctx context.Context, surface identity.Surface, phone, code string) error {
	settings, err := n.service.ReadSMSRuntime(ctx)
	if err != nil {
		return identity.ErrOTPProviderUnavailable
	}
	if settings.OTPConfigured() {
		return smsir.New(settings.APIKey, settings.TemplateID, settings.OTPParameter).Send(ctx, surface, phone, code)
	}
	if n.preview != nil {
		return n.preview.Send(ctx, surface, phone, code)
	}
	return identity.ErrOTPProviderUnavailable
}

func registerMessageWorker(lifecycle fx.Lifecycle, s *backoffice.Service) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	sender := &outboundMessageSender{service: s}
	lifecycle.Append(fx.Hook{OnStart: func(context.Context) error {
		go func() {
			defer close(done)
			tick := time.NewTicker(5 * time.Second)
			defer tick.Stop()
			var nextReminderCheck time.Time
			for {
				run, stop := context.WithTimeout(ctx, 45*time.Second)
				if now := time.Now(); !now.Before(nextReminderCheck) {
					nextReminderCheck = now.Add(5 * time.Minute)
					check, endCheck := context.WithTimeout(run, 10*time.Second)
					if e := s.QueueFinanceDueReminders(check); e != nil && ctx.Err() == nil {
						slog.Warn("settlement reminder check failed")
					}
					endCheck()
				}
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

type outboundMessageSender struct {
	service *backoffice.Service
}

func (s *outboundMessageSender) Deliver(ctx context.Context, m commerce.Message) backoffice.MessageResult {
	if m.Channel == commerce.OrderAlertSMS {
		settings, err := s.service.ReadSMSRuntime(ctx)
		if err != nil || settings.APIKey == "" {
			return backoffice.MessageResult{Outcome: "blocked"}
		}
		return (&smsir.MessageSender{APIKey: settings.APIKey}).Deliver(ctx, m)
	}
	if m.Channel != "bale" {
		return backoffice.MessageResult{Outcome: "permanent"}
	}
	token, enabled, e := s.service.BaleMessageCredentials(ctx, m)
	if e != nil {
		return backoffice.MessageResult{Outcome: "blocked"}
	}
	if !enabled {
		return backoffice.MessageResult{Outcome: "cancelled"}
	}
	return (&bale.Sender{}).Send(ctx, token, m.Recipient, m.Text)
}
