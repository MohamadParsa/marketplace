package backoffice

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func torobPayOrder(w *Workspace, q *commerce.Quote, p *commerce.Purchase, a *commerce.GatewayAttempt) map[string]any {
	if q == nil || p == nil || q.GatewayMarkup != a.Markup || int64(q.Total+a.Markup) != a.ProviderAmount || len(q.Lines) == 0 {
		return nil
	}
	phone := ""
	for _, user := range w.Users {
		if user.ID == p.UserID {
			phone = identity.NormalizePhone(user.Phone)
			break
		}
	}
	address := q.Address
	if !accountPhone.MatchString(phone) || strings.TrimSpace(address.Recipient) == "" ||
		strings.TrimSpace(address.Street) == "" || strings.TrimSpace(address.City) == "" ||
		strings.TrimSpace(address.Province) == "" || len(normalizeDigits(address.PostalCode)) != 10 {
		return nil
	}
	items := make([]map[string]any, 0, len(q.Lines))
	for _, line := range q.Lines {
		product, err := findProduct(w, line.ProductID)
		if err != nil {
			return nil
		}
		category := ""
		for _, row := range w.Categories {
			if row.ID == product.CategoryID {
				category = row.Name
				break
			}
		}
		if category == "" || line.Name == "" || line.OfferID == "" || line.Quantity <= 0 {
			return nil
		}
		items = append(items, map[string]any{"id": line.OfferID, "name": line.Name, "count": line.Quantity,
			"amount": int64(line.UnitPrice), "category": category})
	}
	var discount commerce.Amount
	if q.Discount != nil {
		discount = q.Discount.Amount
	}
	shipping := q.ShippingTotal + q.PackagingTotal
	if q.Subtotal+shipping-discount != q.Total {
		return nil
	}
	if a.Markup > 0 {
		items = append(items, map[string]any{"id": "gateway-markup", "name": "هزینه پرداخت درگاه", "count": 1,
			"amount": int64(a.Markup), "category": "هزینه پرداخت"})
	}
	cart := map[string]any{"cartId": q.ID, "totalAmount": a.ProviderAmount, "shippingAmount": int64(shipping),
		"isShipmentIncluded": shipping > 0, "isTaxIncluded": false, "taxAmount": 0, "cartItems": items}
	return map[string]any{
		"amount": a.ProviderAmount, "discountAmount": int64(discount), "transactionId": a.RequestToken,
		"returnURL": a.CallbackURL, "registration_phone_number": phone, "customer_full_name": address.Recipient,
		"address": address.Street, "province": address.Province, "city": address.City, "postalCode": normalizeDigits(address.PostalCode),
		"cartList": []map[string]any{cart},
	}
}

func (s *Service) RecordTorobPayCallback(ctx context.Context, id, host, transaction, state, amount string) (GatewayReturn, error) {
	amountRial, err := strconv.ParseInt(amount, 10, 64)
	if err != nil || amountRial <= 0 || state != "OK" && state != "FAILED" {
		return GatewayReturn{}, ErrInvalid
	}
	var responseToken string
	err = s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		a := gatewayAttempt(commerceState(w), id)
		if a == nil || a.Gateway.Provider != torobPayProvider || a.Gateway.Connection.Values["environment"] == torobPaySimulation ||
			a.Gateway.ResponseToken == "" || !liveCallbackHostMatches(a.Gateway.CallbackURL, host) ||
			a.Gateway.RequestToken != transaction || a.Gateway.ProviderAmount != amountRial {
			return ErrNotFound
		}
		g := a.Gateway
		responseToken = g.ResponseToken
		if g.VerifiedAt == nil && !gatewayBusy(g.VerifyStartedAt, true, s.clock.Now()) {
			call := gatewayCall("callback", http.MethodPost, TorobPayCallbackPath, nil)
			recordGatewayReply(&call, map[string]any{"state": state, "amount": amountRial, "transactionId": transaction},
				"نتیجهٔ بازگشت مرورگر؛ وضعیت قطعی از API ترب‌پی خوانده می‌شود.", "")
			appendGatewayCall(g, call)
		}
		return nil
	})
	if err != nil {
		return GatewayReturn{}, err
	}
	return s.CompleteGatewayPayment(ctx, torobPayProvider, id, responseToken)
}

func torobPayMaySettle(w Workspace, a *commerce.PaymentAttempt, now time.Time) bool {
	c := w.Commerce
	p := findPurchase(c, a.PurchaseID)
	if p == nil || a.Status == "cancelled" || requirePurchaseAccess(w, p.UserID) != nil {
		return false
	}
	q := gatewayPendingQuote(c, p, now)
	return q != nil && q.ID == a.QuoteID && q.PaymentMethod.GatewayProvider == torobPayProvider &&
		currentGatewayAttempt(c, q.ID) == a && q.Total == a.Amount
}

func finishTorobPayPayment(w *Workspace, a *commerce.PaymentAttempt, reference string, now time.Time) error {
	c := commerceState(w)
	p := findPurchase(c, a.PurchaseID)
	if p == nil {
		return ErrNotFound
	}
	eligible := torobPayMaySettle(*w, a, now)
	g := a.Gateway
	g.Reference, g.VerifiedAt = reference, &now
	simulation := g.Connection.Values["environment"] == torobPaySimulation
	if !simulation {
		a.Status, a.FailureCode = "paid-external-review", "torobpay_external_review"
	}
	if !eligible {
		if simulation {
			a.Status, a.FailureCode = "cancelled", "simulation_order_no_longer_eligible"
		}
		return nil
	}
	before := messageEventIDs(*w)
	if _, err := finalizePurchaseWithExternal(w, identity.User{}, PurchaseAdminInput{ID: p.ID, Version: p.Version},
		a.ID+":paid", now, a.Amount); err != nil {
		return err
	}
	if p.Status == "confirmed" {
		a.Status, a.FailureCode = "paid", ""
		closeGatewayAttempts(c, p.ID, a.ID, "order_paid", now)
	} else if simulation {
		a.Status, a.FailureCode = "cancelled", "simulation_order_no_longer_eligible"
	}
	enqueueCommerceMessages(w, before, now)
	return nil
}

type TorobPaySimulationView struct {
	Attempt, Ticket, AmountRial string
}

func torobPaySimulationAttempt(w *Workspace, attempt, ticket string) (*commerce.PaymentAttempt, *commerce.Purchase, error) {
	c := commerceState(w)
	a := gatewayAttempt(c, attempt)
	if a == nil || a.Gateway.Provider != torobPayProvider || a.Gateway.Connection.Values["environment"] != torobPaySimulation ||
		len(ticket) != 64 || ticket != a.Gateway.ResponseToken {
		return nil, nil, ErrNotFound
	}
	p := findPurchase(c, a.PurchaseID)
	if p == nil || a.Purpose != "gateway-payment" {
		return nil, nil, ErrNotFound
	}
	return a, p, nil
}

func (s *Service) ReadTorobPaySimulation(ctx context.Context, attempt, ticket string) (TorobPaySimulationView, error) {
	if !s.digipaySimulationAllowed() {
		return TorobPaySimulationView{}, ErrNotFound
	}
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return TorobPaySimulationView{}, err
	}
	a, p, err := torobPaySimulationAttempt(&w, attempt, ticket)
	if err != nil || !gatewayRedirectAllowed(w.Commerce, a, p, s.clock.Now()) || a.Gateway.SimulationResult != "" {
		return TorobPaySimulationView{}, ErrNotFound
	}
	return TorobPaySimulationView{Attempt: attempt, Ticket: ticket, AmountRial: strconv.FormatInt(a.Gateway.ProviderAmount, 10)}, nil
}

func (s *Service) RecordTorobPaySimulation(ctx context.Context, attempt, ticket, outcome string) (GatewayReturn, error) {
	var target GatewayReturn
	if !s.digipaySimulationAllowed() || outcome != "success" && outcome != "failure" {
		return target, ErrInvalid
	}
	err := s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		a, p, err := torobPaySimulationAttempt(w, attempt, ticket)
		if err != nil {
			return err
		}
		target = GatewayReturn{OrderNumber: strconv.FormatInt(p.Number, 10), VitrineID: p.VitrineID, Outcome: a.Status}
		g := a.Gateway
		if g.SimulationResult != "" {
			if g.SimulationResult != outcome {
				return ErrConflict
			}
			return nil
		}
		if !torobPayMaySettle(*w, a, s.clock.Now()) {
			return ErrConflict
		}
		g.SimulationResult = outcome
		a.UpdatedAt = s.clock.Now()
		call := gatewayCall("callback", http.MethodPost, "/payments/torobpay/test", map[string]any{"simulation": true, "result": outcome})
		if outcome == "failure" {
			a.Status, a.FailureCode, target.Outcome = "failed", "gateway_payment_declined", "failed"
			call.CustomerMessage = "پرداخت آزمایشی ترب‌پی موفق نبود."
		}
		appendGatewayCall(g, call)
		return nil
	})
	if err != nil || outcome == "failure" {
		return target, err
	}
	return s.CompleteGatewayPayment(ctx, torobPayProvider, attempt, ticket)
}
