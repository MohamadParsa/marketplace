package commerce

import "testing"

func TestGatewayCurrencyUsesFixedTomanRialRatio(t *testing.T) {
	if SiteCurrency != CurrencyToman || RialPerToman != 10 {
		t.Fatal("currency defaults")
	}
	for _, tc := range []struct {
		amount   Amount
		currency Currency
		want     int64
	}{
		{100000, CurrencyToman, 10000}, {100000, CurrencyRial, 100000},
		{101, CurrencyRial, 101}, {10, CurrencyToman, 1},
		{MaxAmount, CurrencyRial, int64(MaxAmount)},
		{MaxAmount - MaxAmount%RialPerToman, CurrencyToman, int64(MaxAmount / RialPerToman)},
	} {
		got, err := GatewayAmount(tc.amount, tc.currency)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: %d %v", tc, got, err)
		}
	}
	for _, tc := range []struct {
		amount   Amount
		currency Currency
	}{
		{101, CurrencyToman}, {1, CurrencyToman}, {100, Currency("USD")},
		{0, CurrencyToman}, {-10, CurrencyRial}, {MaxAmount + 1, CurrencyRial},
	} {
		if _, err := GatewayAmount(tc.amount, tc.currency); err == nil {
			t.Fatalf("accepted invalid amount/unit %+v", tc)
		}
	}
	amount, err := ParseToman("10000")
	if err != nil || amount != 100000 || Toman(amount) != "10000" {
		t.Fatal("site/ledger conversion changed")
	}
}
