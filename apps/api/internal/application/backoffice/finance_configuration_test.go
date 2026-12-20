package backoffice

import (
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

func TestFinanceCalendarMonthlyPersianAndHoliday(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.March, 24, 10, 0, 0, 0, loc)
	want := "2026-03-26" // Day 5 of Farvardin is a holiday in this contract.
	contract := finance.GatewayContract{
		TimeZone: "Asia/Tehran", MonthCalendar: "persian", SettlementMonthDays: []int{5, 20},
		HolidayPolicy: "next_working_day", WorkingWeekdays: []int{0, 1, 2, 3, 4, 6}, Holidays: []string{"2026-03-25"},
	}
	got, err := expectedSettlementAt(contract, start)
	if err != nil || got == nil || got.Format(time.DateOnly) != want {
		t.Fatalf("monthly settlement got %v, %v; want %s", got, err, want)
	}
	contract.SettlementMonthDays = nil
	contract.SettlementWeekdays = []int{5}
	contract.HolidayPolicy = "skip"
	if _, err := expectedSettlementAt(contract, start); err == nil {
		t.Fatal("incompatible weekdays must yield a bounded error")
	}
}

func TestFinanceDueReminderGroupsAndDeduplicatesByStoreAndDay(t *testing.T) {
	now := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	paid, created := now.Add(-48*time.Hour), now.Add(-49*time.Hour)
	w := Workspace{
		Stores: []store.Store{{ID: "store-1", Name: "فروشگاه آزمایشی"}},
		Orders: []orders.Order{{ID: "order-1", StoreID: "store-1", PurchaseID: "p1",
			Items: []orders.Item{{ID: "line-1", ProductID: "product-1", OfferID: "offer-1", Quantity: 1}}}},
		FinanceSellerPolicies: []finance.SellerPolicy{{StoreID: "store-1", Anchor: "paid", Days: 1, DayBasis: finance.DueCalendar, ValidFrom: created.Add(-time.Hour)}},
		Commerce: &commerce.State{
			Purchases: []commerce.Purchase{{ID: "p1", QuoteID: "q1", CreatedAt: created, ConfirmedAt: &paid}},
			Quotes:    []commerce.Quote{{ID: "q1", Lines: []commerce.LineSnapshot{{StoreID: "store-1", ProductID: "product-1", OfferID: "offer-1", Quantity: 1, UnitPrice: 8800000}}}},
			Integrations: &commerce.Integrations{
				Bale: commerce.BaleSettings{EncryptedToken: "fixture", BackofficeURL: "https://backoffice.example.test"},
				BaleGroups: []commerce.BaleGroup{
					{ID: "finance", ChatID: "1", Enabled: true, Events: []string{BaleSettlementDue}},
					{ID: "other", ChatID: "2", Enabled: true, Events: []string{"order.paid"}},
				},
			},
		},
	}
	if enqueueFinanceDueReminders(&w, paid.Add(time.Minute), "2026-12-12") {
		t.Fatal("sent a reminder before the due date")
	}
	if !enqueueFinanceDueReminders(&w, now, "2026-12-14") || enqueueFinanceDueReminders(&w, now, "2026-12-14") {
		t.Fatal("expected exactly one enqueue on the first scan of the day")
	}
	if len(w.Commerce.Messages) != 1 || w.Commerce.Messages[0].BaleGroupID != "finance" || w.Commerce.Messages[0].Event != BaleSettlementDue {
		t.Fatalf("unexpected reminder routing: %+v", w.Commerce.Messages)
	}
}

func TestFinanceCalendarSellerTermsUseSeparateAnchorsAndOffsets(t *testing.T) {
	paid := time.Date(2026, time.December, 14, 9, 0, 0, 0, time.UTC)
	first, err := sellerPolicyDue(finance.SellerPolicy{Days: 2, DayBasis: finance.DueCalendar}, paid)
	if err != nil {
		t.Fatal(err)
	}
	second, err := sellerPolicyDue(finance.SellerPolicy{Days: 5, DayBasis: finance.DueCalendar}, paid)
	if err != nil || second.Sub(*first) != 72*time.Hour {
		t.Fatalf("different store terms: %v %v %v", first, second, err)
	}
}

func TestFinanceAllocationsCapEachOrderLine(t *testing.T) {
	doc := finance.SettlementDocument{ID: "doc", Lines: []finance.SettlementLine{{ID: "first", Amount: 5000000}, {ID: "second", Amount: 4000000}}}
	input := FinanceSettlementPaymentInput{ExternalAmount: 8000000, Allocations: []finance.PaymentAllocation{{LineID: "first", ExternalAmount: 5000000}, {LineID: "second", ExternalAmount: 3000000}}}
	first, err := settlementPaymentAllocations(doc, nil, input)
	if err != nil || len(first) != 2 {
		t.Fatalf("first: %+v %v", first, err)
	}
	previous := []finance.SettlementPayment{{SettlementID: "doc", ExternalAmount: 8000000, Allocations: first}}
	input.ExternalAmount = 1000001
	input.Allocations = []finance.PaymentAllocation{{LineID: "second", ExternalAmount: 1000001}}
	if _, err := settlementPaymentAllocations(doc, previous, input); err == nil {
		t.Fatal("allowed amount above order line balance")
	}
	input.ExternalAmount = 1000000
	input.Allocations[0].ExternalAmount = 1000000
	if _, err := settlementPaymentAllocations(doc, previous, input); err != nil {
		t.Fatal(err)
	}
}

func TestFinanceProfileComponentBasisAndCategoryOverride(t *testing.T) {
	profile := finance.CommissionProfile{Rates: []finance.CommissionProfileRate{
		{ItemID: "sale", Basis: "sale", RateBPS: 200}, {ItemID: "sale", CategoryID: "target", Basis: "sale", RateBPS: 300},
		{ItemID: "growth", Basis: "sale", RateBPS: 100}, {ItemID: "tax", Basis: "fee", RateBPS: 1000},
	}}
	components, sum := commissionComponents(profile, "target", 20000000, 0, nil)
	if len(components) != 3 || sum != 880000 || components[2].BaseAmount != 800000 {
		t.Fatalf("unexpected component breakdown: %+v sum %d", components, sum)
	}
}

func TestFinanceProfileCategoryInheritancePrefersNearestEnabledRate(t *testing.T) {
	categories := []catalog.Category{{ID: "top"}, {ID: "mid", ParentID: "top"}, {ID: "leaf", ParentID: "mid"}, {ID: "other"}}
	profile := finance.CommissionProfile{Rates: []finance.CommissionProfileRate{
		{ItemID: "sale", Basis: "sale", RateBPS: 100},
		{ItemID: "sale", Basis: "sale", RateBPS: 200, CategoryID: "top", IncludeDescendants: true},
		{ItemID: "sale", Basis: "sale", RateBPS: 300, CategoryID: "mid"},
	}}
	for _, test := range []struct {
		category string
		rate     int64
	}{{"top", 200}, {"mid", 300}, {"leaf", 200}, {"other", 100}} {
		got, _ := commissionComponents(profile, test.category, 100000, 0, categories)
		if len(got) != 1 || got[0].RateBPS != test.rate {
			t.Fatalf("category %s: %+v", test.category, got)
		}
	}
	profile.Rates[2].IncludeDescendants = true
	got, _ := commissionComponents(profile, "leaf", 100000, 0, categories)
	if len(got) != 1 || got[0].RateBPS != 300 {
		t.Fatalf("nearest rule should win: %+v", got)
	}
}

func TestFinanceCommissionProfileDevelopmentAndTax(t *testing.T) {
	profile := finance.CommissionProfile{Rates: []finance.CommissionProfileRate{
		{ItemID: "base", Basis: "sale", RateBPS: 200},
		{ItemID: "extra", Basis: "sale", RateBPS: 200},
		{ItemID: "development", Basis: "markup", RateBPS: 10000, MarkupTaxBPS: 1000},
		{ItemID: "vat", Basis: "fee", RateBPS: 1000},
	}}
	parts, total := commissionComponents(profile, "audio", 8990000, 899000, nil)
	if len(parts) != 4 || parts[0].Amount != 179800 || parts[1].Amount != 179800 ||
		parts[2].Amount != 817272 || parts[3].BaseAmount != 1176872 || parts[3].Amount != 117687 || total != 1294559 {
		t.Fatalf("unexpected fee components: %+v total %d", parts, total)
	}
	noMarkup, _ := commissionComponents(profile, "audio", 8990000, 0, nil)
	if noMarkup[2].Amount != 0 || noMarkup[3].Amount != 35960 {
		t.Fatalf("markup-free sale: %+v", noMarkup)
	}
}

func TestFinanceZibalClampsFeeAndRetainsManualDailyDue(t *testing.T) {
	at := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	days := 1
	contract := finance.GatewayContract{
		ID: "zibal-contract", GatewayID: "zibal", Currency: "IRR", GatewayFeeBPS: 100,
		GatewayMinFee: 20000, GatewayMaxFee: 200000, MaximumTransaction: 4000000000,
		SettlementMode: "manual", DueDays: &days, DueDayBasis: finance.DueCalendar,
		TimeZone: "Asia/Tehran", ValidFrom: at.Add(-time.Hour), Active: true, Version: 1,
	}
	for i, test := range []struct{ gross, fee int64 }{{1000000, 20000}, {5000000, 50000}, {4000000000, 200000}, {4000000001, 0}} {
		state := Workspace{FinanceGatewayContracts: []finance.GatewayContract{contract}}
		projectGatewayReceivable(&state, finance.Operation{
			ID: "operation", EventType: finance.OperationPaymentSucceeded, PaymentAttemptID: "attempt",
			GatewayID: "zibal", Currency: "IRR", Amount: test.gross, OccurredAt: at,
		}, at)
		row := state.FinanceReceivables[0]
		if test.fee == 0 {
			if row.ExceptionCode != "over_transaction_limit" {
				t.Fatalf("case %d: %+v", i, row)
			}
			continue
		}
		if row.Status != finance.ReceivableEstimated || row.GatewayFee != test.fee || row.NetAmount != test.gross-test.fee ||
			row.ExpectedAt == nil || !row.ExpectedAt.Equal(at.Add(24*time.Hour)) {
			t.Fatalf("case %d: %+v", i, row)
		}
	}
}

func TestVerifiedGatewayFinanceUsesGatewayPartOnce(t *testing.T) {
	at := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	days := 2
	state := Workspace{FinanceGatewayContracts: []finance.GatewayContract{
		{ID: "contract-four", GatewayID: "gateway", SubGatewayID: "bnpl_4", Currency: "IRR", GatewayFeeBPS: 200, ValidFrom: at.Add(-time.Hour), Active: true, Version: 2, DueDays: &days},
	}}
	attempt := commerce.PaymentAttempt{ID: "gateway-attempt-mixed", Amount: 6000000, Gateway: &commerce.GatewayAttempt{
		Provider: "digipay", Plan: "bnpl_4", Connection: commerce.GatewaySettings{ID: "gateway"},
	}}
	recordVerifiedGatewayFinance(&state, &attempt, at)
	recordVerifiedGatewayFinance(&state, &attempt, at)
	if len(state.FinanceOperations) != 1 || len(state.FinanceReceivables) != 1 {
		t.Fatal("verified payment was recorded more than once")
	}
	row := state.FinanceReceivables[0]
	if row.GrossAmount != 6000000 || row.NetAmount != 5880000 || row.ContractVersion != 2 || row.ExpectedAt == nil {
		t.Fatalf("commission or due date did not use the payment portion: %+v", row)
	}
}
