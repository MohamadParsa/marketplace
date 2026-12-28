package backoffice

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// This adapter never contacts the payment provider. Only a verified loopback
// review runtime can construct a connection or record a simulated outcome.
type digipaySimulationAdapter struct{}

func (digipaySimulationAdapter) request(_ context.Context, _ *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	call := gatewayCall("request", http.MethodPost, "local-simulation:digipay/ticket", map[string]any{"plan": a.Plan, "amount": a.ProviderAmount})
	if c.Environment != digipaySimulation {
		return "", call, errGatewayResponse
	}
	if _, ok := lookupDigipayPlan(a.Plan); !ok {
		return "", call, errGatewayResponse
	}
	token := hashToken("digipay-local-ticket:" + a.RequestToken)
	call.Response = `{"simulation":true,"ticket":"[redacted]"}`
	return token, call, nil
}
func (digipaySimulationAdapter) verify(_ context.Context, _ *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	call := gatewayCall("verify", http.MethodPost, "local-simulation:digipay/verify", map[string]any{"plan": a.Plan, "amount": a.ProviderAmount})
	if c.Environment != digipaySimulation || a.SimulationResult != "success" {
		call.Response = `{"simulation":true,"status":"unpaid"}`
		return "", call, errGatewayPending
	}
	call.Response = `{"simulation":true,"status":"verified"}`
	return "TEST-" + a.RequestToken[:12], call, nil
}
func (digipaySimulationAdapter) redirect(_ gatewayConnection, _ string) string { return "" }

func gatewayAttemptRedirect(c gatewayConnection, a *commerce.GatewayAttempt) string {
	if c.Provider == carbonProvider {
		return carbonRedirect(a.ProviderRedirect, c.CarbonRedirectHost)
	}
	if c.Provider == torobPayProvider && c.Environment != torobPaySimulation {
		return torobPayRedirectURL(a.ProviderRedirect)
	}
	if c.Provider != digipayProvider && c.Provider != torobPayProvider {
		return gatewayAdapters[c.Provider].redirect(c, a.ResponseToken)
	}
	if c.Environment == gatewayLocalLive {
		return digipayRedirectURL(a.ProviderRedirect)
	}
	u, err := url.Parse(a.CallbackURL)
	if err != nil || (c.Provider == digipayProvider && c.Environment != digipaySimulation) ||
		(c.Provider == torobPayProvider && c.Environment != torobPaySimulation) || !gatewayLoopbackHost(u.Hostname()) {
		return ""
	}
	u.Path = "/payments/" + c.Provider + "/test"
	queries := u.Query()
	queries.Set("ticket", a.ResponseToken)
	u.RawQuery = queries.Encode()
	return u.String()
}

type DigipaySimulationTicket struct {
	Attempt, Ticket, Plan, PlanName, PurchaseType, ProviderID, AmountRial, AmountToman string
}
type DigipaySimulationCallback struct {
	Attempt, Ticket, Plan, PurchaseType, ProviderID, AmountRial, Result string
}

func (s *Service) AllowDigipaySimulator(host string) bool {
	if !s.digipaySimulationAllowed() {
		return false
	}
	base, err := url.Parse(s.gatewayPublicBaseURL)
	u, e := url.Parse("http://" + host)
	return err == nil && e == nil && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" &&
		gatewayLoopbackHost(u.Hostname()) && u.Port() == base.Port()
}

func simulationAttempt(c *commerce.State, attempt, ticket string) (*commerce.PaymentAttempt, *commerce.Purchase, error) {
	a := gatewayAttempt(c, attempt)
	if a == nil || a.Gateway.Provider != digipayProvider || a.Gateway.Connection.Values["environment"] != digipaySimulation ||
		len(ticket) != 64 || subtle.ConstantTimeCompare([]byte(a.Gateway.ResponseToken), []byte(ticket)) != 1 {
		return nil, nil, ErrNotFound
	}
	p := findPurchase(c, a.PurchaseID)
	if p == nil || a.Purpose != "gateway-payment" {
		return nil, nil, ErrNotFound
	}
	return a, p, nil
}

func (s *Service) ReadDigipaySimulation(ctx context.Context, attempt, ticket string) (DigipaySimulationTicket, error) {
	if !s.digipaySimulationAllowed() {
		return DigipaySimulationTicket{}, ErrNotFound
	}
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return DigipaySimulationTicket{}, e
	}
	c := commerceState(&w)
	a, p, e := simulationAttempt(c, attempt, ticket)
	if e != nil || !gatewayRedirectAllowed(c, a, p, s.clock.Now()) || a.Gateway.SimulationResult != "" || currentGatewayAttempt(c, a.QuoteID) != a {
		return DigipaySimulationTicket{}, ErrNotFound
	}
	g := a.Gateway
	plan, ok := lookupDigipayPlan(g.Plan)
	if !ok {
		return DigipaySimulationTicket{}, ErrInvalidMethod
	}
	return DigipaySimulationTicket{
		Attempt: attempt, Ticket: ticket, Plan: g.Plan, PlanName: plan.Name, PurchaseType: digipayPlanType(plan), ProviderID: g.RequestToken,
		AmountRial: strconv.FormatInt(g.ProviderAmount, 10), AmountToman: commerce.Toman(a.Amount + g.Markup),
	}, nil
}

func (s *Service) RecordDigipaySimulation(ctx context.Context, in DigipaySimulationCallback) (GatewayReturn, error) {
	var result GatewayReturn
	if !s.digipaySimulationAllowed() {
		return result, ErrNotFound
	}
	switch in.Result {
	case "success", "failure", "cancel", "unknown":
	default:
		return result, ErrInvalid
	}
	var verify bool
	err := s.repository.Update(ctx, func(w *Workspace) error {
		c := commerceState(w)
		a, p, e := simulationAttempt(c, in.Attempt, in.Ticket)
		if e != nil {
			return e
		}
		g := a.Gateway
		plan, ok := lookupDigipayPlan(g.Plan)
		if !ok || in.Plan != g.Plan || in.PurchaseType != digipayPlanType(plan) ||
			in.ProviderID != g.RequestToken || in.AmountRial != strconv.FormatInt(g.ProviderAmount, 10) {
			return ErrInvalid
		}
		result.OrderNumber = strconv.FormatInt(p.Number, 10)
		result.VitrineID = p.VitrineID
		if g.VerifiedAt != nil || g.SimulationResult != "" {
			verify = g.VerifiedAt == nil && g.SimulationResult == "success" && in.Result == "success"
			return nil
		}
		if currentGatewayAttempt(c, a.QuoteID) != a || !gatewayRedirectAllowed(c, a, p, s.clock.Now()) {
			return ErrConflict
		}
		g.SimulationResult = in.Result
		verify = in.Result == "success"
		a.UpdatedAt = s.clock.Now()
		call := gatewayCall("callback", http.MethodPost, "/payments/digipay/callback", map[string]any{"simulation": true, "result": in.Result, "plan": g.Plan, "type": digipayPlanType(plan), "amount": g.ProviderAmount})
		switch in.Result {
		case "failure":
			a.Status, a.FailureCode = "failed", "gateway_payment_declined"
			call.CustomerMessage = "شبیه‌ساز دیجی‌پی پرداخت را ناموفق اعلام کرد (کد failure)."
		case "cancel":
			a.Status, a.FailureCode = "cancelled", "customer_cancelled"
			call.CustomerMessage = "پرداخت آزمایشی لغو شد (کد cancel)."
		case "unknown":
			a.Status, a.FailureCode = "gateway-error", "gateway_payment_pending"
			call.CustomerMessage = "شبیه‌ساز دیجی‌پی نتیجهٔ قطعی برنگرداند (کد unknown)."
		}
		appendGatewayCall(g, call)
		return nil
	})
	if err != nil || !verify {
		return result, err
	}
	return s.CompleteGatewayPayment(ctx, digipayProvider, in.Attempt, in.Ticket)
}

func finishDigipayPayment(w *Workspace, a *commerce.PaymentAttempt, reference string, now time.Time) error {
	c := commerceState(w)
	p := findPurchase(c, a.PurchaseID)
	g := a.Gateway
	live := g.Connection.Values["environment"] == gatewayLocalLive
	if p == nil || !live && g.SimulationResult != "success" {
		return ErrInvalidMethod
	}
	g.Reference, g.VerifiedAt = reference, &now
	q := gatewayPendingQuote(c, p, now)
	if live {
		a.Status, a.FailureCode = "paid-external-review", "digipay_external_review"
	}
	if q == nil || q.ID != a.QuoteID || a.Status == "cancelled" || q.PaymentMethod.GatewayPlan != g.Plan ||
		!digipayPlanStillActive(*w, q.PaymentMethod) || gatewayFunds(q) != a.Amount {
		if !live {
			a.Status, a.FailureCode = "cancelled", "simulation_order_no_longer_eligible"
		}
		return nil
	}
	before := messageEventIDs(*w)
	if _, err := finalizePurchaseWithExternal(w, identity.User{}, PurchaseAdminInput{ID: p.ID, Version: p.Version}, a.ID+":paid", now, a.Amount); err != nil {
		return err
	}
	if p.Status == "confirmed" {
		a.Status, a.FailureCode = "paid", ""
		closeGatewayAttempts(c, p.ID, a.ID, "order_paid", now)
	} else {
		if !live {
			a.Status, a.FailureCode = "cancelled", "simulation_order_no_longer_eligible"
		}
	}
	enqueueCommerceMessages(w, before, now)
	return nil
}

func digipayPlanStillActive(w Workspace, m commerce.PaymentMethod) bool {
	if m.GatewayProvider != digipayProvider {
		return false
	}
	for _, candidate := range gatewayPaymentMethods(w) {
		if candidate.ID == m.ID && candidate.GatewayPlan == m.GatewayPlan && candidate.Active {
			return true
		}
	}
	return false
}

func isLocalPaymentTestPurchase(c *commerce.State, p *commerce.Purchase) bool {
	q := findQuote(c, p.QuoteID)
	return q != nil && (q.PaymentMethod.GatewaySimulation || q.PaymentMethod.GatewayLocalLive)
}

func constrainedExternalPayment(c *commerce.State, quote string) bool {
	for _, a := range c.PaymentAttempts {
		if a.QuoteID == quote && (a.Status == "paid" || a.Status == "paid-external-review") && a.Gateway != nil &&
			(a.Gateway.Provider == digipayProvider || a.Gateway.Provider == torobPayProvider || a.Gateway.Provider == carbonProvider) {
			return true
		}
	}
	return false
}
