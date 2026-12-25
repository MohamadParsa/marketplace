package backoffice

import (
	"context"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestCampaignKeepsConsentedPurchaseOriginAcrossPaymentRetry(t *testing.T) {
	first := "social|organic|audio-picks|hero|instagram"
	last := "sms|sms|audio-picks|message|"
	ctx := operationlog.WithCampaign(context.Background(), first+";"+last)
	before := Workspace{}
	w := Workspace{Commerce: &commerce.State{Quotes: []commerce.Quote{{ID: "original", CartID: "cart", Total: 1000}}}}
	collectBehavior(ctx, before, &w)

	before.Commerce = &commerce.State{Quotes: w.Commerce.Quotes}
	w.Commerce.Purchases = []commerce.Purchase{{ID: "purchase", QuoteID: "original", Status: "pending"}}
	collectBehavior(context.Background(), before, &w)

	before.Commerce = &commerce.State{Purchases: []commerce.Purchase{w.Commerce.Purchases[0]}, Quotes: w.Commerce.Quotes}
	w.Commerce.Quotes = append(w.Commerce.Quotes, commerce.Quote{ID: "retry", CartID: "cart", Total: 1100})
	w.Commerce.Purchases[0].QuoteID = "retry"
	w.Commerce.Purchases[0].Status = "confirmed"
	events := collectBehavior(context.Background(), before, &w)
	for _, event := range events {
		if event.event.EventName != "checkout.paid" {
			continue
		}
		if event.origin.Campaign == nil || event.origin.Campaign.First != first || event.origin.Campaign.Last != last {
			t.Fatalf("wrong campaign on retry: %+v", event.origin)
		}
		return
	}
	t.Fatal("payment event was not recorded")
}

func TestCampaignPreviewRejectsSensitiveParams(t *testing.T) {
	safe := "sms|sms|audio-picks|message|"
	for _, value := range []string{"sms|sms|phone09123456789|message|", "sms|sms|name@example.test|message|", "sms|sms|safe|message|example.test"} {
		if campaign := operationlog.Campaign(operationlog.WithCampaign(context.Background(), safe+";"+value)); campaign.First != "" {
			t.Fatal("unapproved campaign content was accepted")
		}
	}
}
