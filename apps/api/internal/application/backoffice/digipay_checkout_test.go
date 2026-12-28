package backoffice_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func enableDigipayFixture(t *testing.T, h *commerceHarness) backoffice.GatewaySettingsInput {
	t.Helper()
	ctx := context.Background()
	if err := h.s.ConfigureGatewayCallbackBase("http://localhost:5197", true); err != nil {
		t.Fatal(err)
	}
	input := backoffice.GatewaySettingsInput{Provider: "digipay", Name: "دیجی‌پی", Active: true, AllCategories: true, MinToman: "0",
		Values: map[string]string{"plan_bnpl_4": "true", "plan_bnpl_6": "true", "plan_loan": "true"},
	}
	raw, e := h.s.SaveGatewaySettings(ctx, h.admin, input, h.key())
	saved := decodeCommerce[backoffice.GatewaySettingsView](t, raw, e)
	if !saved.ExecutionReady {
		t.Fatal("local simulator could not start")
	}
	ds, e := h.s.ReadSales(ctx, h.admin)
	if e != nil {
		t.Fatal(e)
	}
	ds.Methods = append(ds.Methods,
		commerce.SalesMethod{ID: "credit-four", Name: "اعتباری چهار", Active: true, MarkupBPS: 200, PaymentMethodIDs: []string{"gateway:digipay:bnpl_4"}},
		commerce.SalesMethod{ID: "credit-six", Name: "اعتباری شش", Active: true, MarkupBPS: 500, PaymentMethodIDs: []string{"gateway:digipay:bnpl_6"}},
		commerce.SalesMethod{ID: "loan", Name: "فروش اقساطی", Active: true, MarkupBPS: 800, PaymentMethodIDs: []string{"gateway:digipay:loan"}},
		commerce.SalesMethod{ID: "credit-one", Name: "فروش تک‌قسطه", Active: true, MarkupBPS: 0, PaymentMethodIDs: []string{"gateway:digipay:bnpl_1"}},
	)
	if _, e = h.s.SaveSales(ctx, h.admin, ds.SalesSettings, h.key()); e != nil {
		t.Fatal(e)
	}
	return saved.GatewaySettingsInput
}

func TestDigipayPlansIndependentMarkupAndCheckoutSimulation(t *testing.T) {
	ctx := context.Background()
	h := newCommerceHarness(t)
	settings := enableDigipayFixture(t, h)
	h.add(t, h.buyer, "offer1", 1)
	in := h.v2Input(t, h.buyer)
	in.PaymentMethodID = ""
	prev, e := h.s.PreviewCheckout(ctx, h.buyer, in)
	if e != nil {
		t.Fatal(e)
	}
	plans := map[string]backoffice.MethodEligibility{}
	for _, m := range prev.Methods {
		if m.GatewayProvider == "digipay" {
			plans[m.GatewayPlan] = m
		}
	}
	if len(plans) != 3 || !plans["bnpl_4"].Eligible || !plans["bnpl_6"].Eligible || !plans["loan"].Eligible ||
		plans["bnpl_4"].TotalToman != "122000" || plans["bnpl_6"].TotalToman != "125000" || plans["loan"].TotalToman != "128000" {
		t.Fatalf("plan availability or amounts are incorrect: Four=%s Six=%s Loan=%s PlanCount=%d", plans["bnpl_4"].TotalToman, plans["bnpl_6"].TotalToman, plans["loan"].TotalToman, len(plans))
	}
	in.PaymentMethodID = "gateway:digipay:bnpl_1"
	if _, e = h.s.PreviewCheckout(ctx, h.buyer, in); !errors.Is(e, backoffice.ErrInvalidMethod) {
		t.Fatal("disabled plan can be selected", e)
	}
	in.PaymentMethodID = "gateway:digipay:bnpl_6"
	markup := 200
	settings.MarkupBPS = &markup
	raw, e := h.s.SaveGatewaySettings(ctx, h.admin, settings, h.key())
	settings = decodeCommerce[backoffice.GatewaySettingsView](t, raw, e).GatewaySettingsInput
	q := h.v2Quote(t, h.buyer, in)
	if q.SalesMethod == nil || q.SalesMethod.ID != "credit-six" || q.MarkupToman != "5000" {
		t.Fatal("selected plan was not frozen in quote")
	}
	if q.TotalToman != "125000" || q.GatewayMarkupToman != "2500" || q.FundingToman != "127500" {
		t.Fatal("gateway markup was not applied after sales markup and shipping")
	}
	p := h.v2Accept(t, h.buyer, q)
	start, e := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{RequestHost: "127.0.0.1:5197"}, h.key())
	if e != nil {
		t.Fatal(e)
	}
	readTicket := func(a backoffice.GatewayStartResult) backoffice.DigipaySimulationTicket {
		t.Helper()
		u, err := url.Parse(a.RedirectURL)
		if err != nil || u.Host != "127.0.0.1:5197" || u.Path != "/payments/digipay/test" {
			t.Fatal("not a loopback simulator URL")
		}
		ticket, err := h.s.ReadDigipaySimulation(ctx, a.AttemptID, u.Query().Get("ticket"))
		if err != nil || ticket.PurchaseType != "13" || ticket.AmountRial != "1275000" || ticket.AmountToman != "127500" || ticket.Plan != "bnpl_6" {
			t.Fatal("wrong persisted plan or amount", err)
		}
		return ticket
	}
	input := func(a backoffice.DigipaySimulationTicket, outcome string) backoffice.DigipaySimulationCallback {
		return backoffice.DigipaySimulationCallback{Attempt: a.Attempt, Ticket: a.Ticket, Plan: a.Plan, PurchaseType: a.PurchaseType, ProviderID: a.ProviderID, AmountRial: a.AmountRial, Result: outcome}
	}
	first := readTicket(start)
	bad := input(first, "success")
	bad.Plan = "bnpl_4" // Both BNPL variants have the same provider type.
	if _, e = h.s.RecordDigipaySimulation(ctx, bad); !errors.Is(e, backoffice.ErrInvalid) {
		t.Fatal("same-type wrong plan was accepted", e)
	}
	bad = input(first, "success")
	bad.AmountRial = "1"
	if _, e = h.s.RecordDigipaySimulation(ctx, bad); !errors.Is(e, backoffice.ErrInvalid) {
		t.Fatal("wrong amount was accepted", e)
	}
	if _, e = h.s.RecordDigipaySimulation(ctx, input(first, "failure")); e != nil {
		t.Fatal(e)
	}
	retry, e := h.s.StartGatewayPayment(ctx, h.buyer, p.ID, backoffice.GatewayStartInput{AttemptID: start.AttemptID, RequestHost: "127.0.0.1:5197"}, h.key())
	if e != nil || retry.AttemptID == start.AttemptID {
		t.Fatal("retry did not get independent record", e)
	}
	second := readTicket(retry)
	if _, e = h.s.RecordDigipaySimulation(ctx, input(first, "success")); e != nil {
		t.Fatal(e)
	}
	w, _ := h.repo.Snapshot(ctx)
	if w.Commerce.Purchases[0].ConfirmedAt != nil {
		t.Fatal("closed attempt completed the order")
	}
	for i := 0; i < 2; i++ {
		if _, e = h.s.RecordDigipaySimulation(ctx, input(second, "success")); e != nil {
			t.Fatal(e)
		}
	}
	records, e := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	if e != nil || len(records) != 1 || records[0].PaymentStatus != "paid" || records[0].WalletConsumedToman != "0" {
		t.Fatal("payment was not applied", e)
	}
	w, _ = h.repo.Snapshot(ctx)
	if len(w.Commerce.Entries) != 0 || len(w.Commerce.Messages) != 0 || w.Offers[0].Stock != 4 || len(w.Commerce.PaymentAttempts) < 2 {
		t.Fatal("simulation touched wallet or consumed stock more than once")
	}
	for _, attempt := range w.Commerce.PaymentAttempts {
		if attempt.ID == first.Attempt && attempt.Status != "failed" {
			t.Fatal("failed attempt history was lost")
		}
		if attempt.ID == second.Attempt && (attempt.Status != "paid" || !strings.HasPrefix(attempt.Gateway.Reference, "TEST-")) {
			t.Fatal("simulation did not keep its own receipt")
		}
	}
	if _, e = h.s.AdminCancelPurchase(ctx, h.admin, backoffice.PurchaseAdminInput{ID: p.ID, Version: records[0].Version, Reason: "تست پول اعتباری"}, h.key()); !errors.Is(e, backoffice.ErrInvalidMethod) {
		t.Fatal("settled simulated funding must not be credited to a wallet", e)
	}
	settings.Values["environment"] = "production"
	if _, e = h.s.SaveGatewaySettings(ctx, h.admin, settings, h.key()); e == nil {
		t.Fatal("live payment was enabled")
	}
}

func TestDigipaySimulationOnlyAllowedOnLoopbackReview(t *testing.T) {
	h := newCommerceHarness(t)
	if err := h.s.ConfigureGatewayCallbackBase("https://shop.example.test", true); err != nil {
		t.Fatal(err)
	}
	if h.s.AllowDigipaySimulator("shop.example.test") || h.s.AllowDigipaySimulator("localhost") {
		t.Fatal("simulator available on non-loopback origin")
	}
	if err := h.s.ConfigureGatewayCallbackBase("http://localhost:5197", true); err != nil {
		t.Fatal(err)
	}
	if !h.s.AllowDigipaySimulator("127.0.0.1:5197") || h.s.AllowDigipaySimulator("127.0.0.1:1234") || h.s.AllowDigipaySimulator("evil.example.test:5197") {
		t.Fatal("simulator host is not scoped")
	}
}
