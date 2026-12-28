package backoffice_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestGatewayMarkupIsQuotedAndFrozenForCashPayments(t *testing.T) {
	for _, provider := range []string{"zibal", "zibal-split"} {
		t.Run(provider, func(t *testing.T) {
			ctx := context.Background()
			h := newCommerceHarness(t)
			fixture, settings := configureCheckoutGateway(t, h, "zibal", nil)
			if settings.MarkupBPS == nil || *settings.MarkupBPS != 0 {
				t.Fatal("existing gateway should default to zero markup")
			}
			save := func(bps *int) backoffice.GatewaySettingsInput {
				t.Helper()
				settings.MarkupBPS = bps
				raw, err := h.s.SaveGatewaySettings(ctx, h.admin, settings, h.key())
				return decodeCommerce[backoffice.GatewaySettingsView](t, raw, err).GatewaySettingsInput
			}
			invalid := 10_001
			bad := settings
			bad.MarkupBPS = &invalid
			var fields *backoffice.GatewayFieldError
			if _, err := h.s.SaveGatewaySettings(ctx, h.admin, bad, h.key()); !errors.As(err, &fields) || fields.Fields["markup_bps"] == "" {
				t.Fatalf("out-of-range markup was not rejected: %v", err)
			}
			bps := 250
			settings = save(&bps)
			settings = save(nil)
			if settings.MarkupBPS == nil || *settings.MarkupBPS != bps {
				t.Fatal("an older settings client cleared the markup")
			}
			h.add(t, h.buyer, "offer1", 1)
			input := h.v2Input(t, h.buyer)
			input.PaymentMethodID = "gateway:zibal"
			wantMarkup, wantFunding := "3000", "123000"
			want := int64(1_230_000)
			if provider == "zibal-split" {
				h.credit(t, "20000", false)
				input.WalletToman = "20000"
				wantMarkup, wantFunding = "2500", "102500"
				want = 1_025_000
			}
			q := h.v2Quote(t, h.buyer, input)
			if q.TotalToman != "120000" || q.GatewayMarkupToman != wantMarkup || q.FundingToman != wantFunding {
				t.Fatalf("unexpected quote totals: %s + %s => %s", q.TotalToman, q.GatewayMarkupToman, q.FundingToman)
			}
			purchase := h.v2Accept(t, h.buyer, q)
			nextRate := 500
			settings = save(&nextRate)
			start, err := h.s.StartGatewayPayment(ctx, h.buyer, purchase.ID, backoffice.GatewayStartInput{}, h.key())
			if err != nil || len(fixture.sessions) != 1 {
				t.Fatalf("gateway did not receive the frozen quote: %v", err)
			}
			session := fixture.sessions[0]
			if session.amount != want {
				t.Fatalf("gateway amount: got %d, want %d", session.amount, want)
			}
			session.paid = true
			if provider == "zibal" {
				h.clock.Advance(30 * time.Minute)
				for range 2 {
					result, err := h.s.CompleteGatewayPayment(ctx, "zibal", start.AttemptID, session.token)
					if err != nil || result.Outcome != "paid-credit" {
						t.Fatalf("verified payment for expired order: %+v %v", result, err)
					}
				}
				if got := h.wallet(t, h.buyer).BalanceToman; got != wantFunding {
					t.Fatalf("late payment did not credit the full gateway charge exactly once: %s", got)
				}
				return
			}
			result, err := h.s.CompleteGatewayPayment(ctx, "zibal", start.AttemptID, session.token)
			if err != nil || result.Outcome != "paid" || h.wallet(t, h.buyer).BalanceToman != "0" {
				t.Fatalf("marked-up payment failed to settle the original order once: %+v %v", result, err)
			}
		})
	}
}
