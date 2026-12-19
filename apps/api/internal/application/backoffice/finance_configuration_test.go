package backoffice

import (
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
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
	components, sum := commissionComponents(profile, "target", 20000000)
	if len(components) != 3 || sum != 880000 || components[2].BaseAmount != 800000 {
		t.Fatalf("unexpected component breakdown: %+v sum %d", components, sum)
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
