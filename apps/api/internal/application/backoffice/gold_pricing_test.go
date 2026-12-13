package backoffice

import (
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestGoldPricingDirectRateConversionAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	g := GoldPricing{Rates: []GoldRate{
		{Key: "gram:750", Version: 1, Amount: 75000000, At: now, ExpiresAt: now.Add(24 * time.Hour)},
		{Key: "gram:900", Version: 1, Amount: 95000000, At: now, ExpiresAt: now.Add(time.Hour)},
	}}
	p := GoldProfile{Kind: goldGrams, ReferenceFineness: 750}
	spec := catalog.GoldOffer{WeightMG: 2000, Fineness: 900}
	got, err := priceGold(g, spec, p, now)
	if err != nil || got.Total != 190000000 || got.RateKey != "gram:900" {
		t.Fatalf("direct rate: %+v %v", got, err)
	}
	got, err = priceGold(g, spec, p, now.Add(time.Hour))
	if err != nil || got.Total != 180000000 || got.RateKey != "gram:750" {
		t.Fatalf("converted rate: %+v %v", got, err)
	}
	if got, err = priceGold(g, spec, p, now.Add(24*time.Hour)); err == nil || got != nil {
		t.Fatalf("expired rates remain usable: %+v", got)
	}
	spec.WeightMG = 0
	if got, err = priceGold(g, spec, p, now); err == nil || got != nil {
		t.Fatalf("missing weight used a rate: %+v", got)
	}
	g.Rates = append(g.Rates, GoldRate{Key: "gram:750", Version: 2, At: now, Revoked: true})
	if len(g.ReadModel().Rates) != 1 || g.currentRate("gram:750", now).Version != 0 {
		t.Fatal("revocation revived a rate")
	}
}
