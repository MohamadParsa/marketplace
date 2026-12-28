package backoffice

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const gatewayLease = 25 * time.Second

type PendingGatewayPayment struct {
	PurchaseID  string    `json:"purchase_id"`
	OrderNumber string    `json:"order_number"`
	AttemptID   string    `json:"attempt_id"`
	GatewayName string    `json:"gateway_name"`
	AmountToman string    `json:"amount_toman"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type GatewayStartInput struct {
	AttemptID   string `json:"attempt_id"`
	RequestHost string `json:"-"`
	VerifyOnly  bool   `json:"verify_only,omitempty"`
}
type GatewayStartResult struct {
	AttemptID     string `json:"attempt_id,omitempty"`
	PaymentStatus string `json:"payment_status"`
	RedirectURL   string `json:"redirect_url,omitempty"`
	ErrorMessage  string `json:"error_message,omitempty"`
}

func gatewayFunds(q *commerce.Quote) commerce.Amount {
	amount := q.Total
	if q.Credit != nil {
		amount -= q.Credit.Requested
	}
	return amount
}

func currentGatewayAttempt(c *commerce.State, quote string) *commerce.PaymentAttempt {
	for i := len(c.PaymentAttempts) - 1; i >= 0; i-- {
		a := &c.PaymentAttempts[i]
		if a.QuoteID == quote && a.Gateway != nil {
			return a
		}
	}
	return nil
}

func gatewayOrderPaymentStatus(c *commerce.State, quote string) string {
	if a := currentGatewayAttempt(c, quote); a != nil && a.Status != "cancelled" {
		return a.Status
	}
	return "pending"
}

func gatewayAttempt(c *commerce.State, id string) *commerce.PaymentAttempt {
	for i := range c.PaymentAttempts {
		a := &c.PaymentAttempts[i]
		if a.ID == id && a.Gateway != nil {
			return a
		}
	}
	return nil
}

func gatewaySettlementExists(c *commerce.State, attempt *commerce.PaymentAttempt) bool {
	if attempt == nil || attempt.Purpose == walletGatewayTopup {
		return false
	}
	for _, other := range c.PaymentAttempts {
		if other.ID == attempt.ID ||
			other.PurchaseID != attempt.PurchaseID ||
			other.QuoteID != attempt.QuoteID ||
			other.Purpose == walletGatewayTopup ||
			other.Gateway == nil ||
			other.Gateway.VerifiedAt == nil {
			continue
		}
		if other.Status == "paid" || other.Status == "paid-credit" || other.Status == "paid-external-review" {
			return true
		}
	}
	return false
}

func gatewayPendingQuote(c *commerce.State, p *commerce.Purchase, now time.Time) *commerce.Quote {
	if p == nil || p.Status != "awaiting-confirmation" {
		return nil
	}
	q := findQuote(c, p.QuoteID)
	if q == nil || q.Status != "reserved" || !now.Before(q.ReservedUntil) || q.PaymentMethod.Kind != gatewayMethodKind || gatewayFunds(q) <= 0 || gatewayOrderPaymentStatus(c, p.QuoteID) == "paid-external-review" {
		return nil
	}
	return q
}

func (s *Service) PendingGatewayPayments(ctx context.Context, actor identity.User) ([]PendingGatewayPayment, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return nil, err
	}
	if err = customerActor(w, actor); err != nil {
		return nil, err
	}
	out := []PendingGatewayPayment{}
	c := commerceState(&w)
	now := s.clock.Now()
	for i := len(c.Purchases) - 1; i >= 0; i-- {
		p := &c.Purchases[i]
		if p.UserID != actor.ID || p.VitrineID != VitrineFromContext(ctx).ID {
			continue
		}
		q := gatewayPendingQuote(c, p, now)
		if q == nil || !s.gatewayMethodAvailable(w, q.PaymentMethod) || !allowsVitrineMethod(VitrineFromContext(ctx).PaymentMethodIDs, q.PaymentMethod.ID) {
			continue
		}
		g, _ := configuredGateway(w, q.PaymentMethod.GatewayProvider)
		if !paymentAllowsShipping(g.ShippingMethodIDs, q.Shipments) {
			continue
		}
		a := currentGatewayAttempt(c, q.ID)
		if a != nil && a.Gateway.Provider == carbonProvider && a.Gateway.VerifiedAt != nil {
			continue
		}
		if !storesAllowQuotePayment(w, *q) && (a == nil || a.Gateway.ResponseToken == "") {
			continue
		}
		row := PendingGatewayPayment{PurchaseID: p.ID, OrderNumber: strconv.FormatInt(p.Number, 10), GatewayName: q.PaymentMethod.Name, AmountToman: commerce.Toman(gatewayFunds(q) + q.GatewayMarkup), ExpiresAt: q.ReservedUntil}
		if a != nil {
			row.AttemptID = a.ID
		}
		out = append(out, row)
	}
	return out, nil
}

func closeGatewayAttempts(c *commerce.State, purchase, except, reason string, now time.Time) {
	for i := range c.PaymentAttempts {
		a := &c.PaymentAttempts[i]
		if a.PurchaseID == purchase && a.ID != except && a.Gateway != nil && a.Status == "pending" {
			a.Status = "cancelled"
			a.Gateway.ClosedReason = reason
			if a.FailureCode == "" {
				a.FailureCode = reason
			}
			a.UpdatedAt = now
		}
	}
}

func (s *Service) newGatewayAttempt(g commerce.GatewaySettings, a commerce.PaymentAttempt, markup commerce.Amount, requestHost, description string) (commerce.PaymentAttempt, error) {
	connection, err := s.paymentConnection(g)
	if err != nil {
		return commerce.PaymentAttempt{}, err
	}
	sent, err := gatewayChargedAmount(connection.Provider, connection.Currency, a.Amount, markup)
	if err != nil {
		return commerce.PaymentAttempt{}, err
	}
	callback, err := s.gatewayCallbackForRequest(g.Provider, requestHost)
	if err != nil {
		return commerce.PaymentAttempt{}, err
	}
	if connection.Environment == gatewayLocalLive {
		u, _ := url.Parse(callback)
		if u == nil || requestHost == "" || !strings.EqualFold(requestHost, u.Host) {
			return commerce.PaymentAttempt{}, ErrGatewayCallbackUnavailable
		}
	}
	if connection.Provider == carbonProvider && !strings.HasPrefix(callback, "https://") {
		return commerce.PaymentAttempt{}, ErrInvalidMethod
	}
	query := url.Values{"attempt": {a.ID}}
	// Use a compact merchant order reference and keep the full ID for callback correlation.
	requestToken := hashToken("gateway-attempt:" + a.ID)[:40]
	a.Gateway = &commerce.GatewayAttempt{Provider: g.Provider, RequestToken: requestToken, ProviderAmount: sent, Markup: markup,
		CallbackURL: callback + "?" + query.Encode(), Description: description, Connection: g}
	return a, nil
}

func (s *Service) StartGatewayPayment(ctx context.Context, actor identity.User, purchaseID string, in GatewayStartInput, key string) (out GatewayStartResult, startErr error) {
	ctx = s.observeContext(ctx)
	stage := "check-previous"
	defer func() { startErr = s.observeGatewayStartFailure(ctx, actor, purchaseID, stage, startErr) }()
	// Recover a verified provider payment before replacing the current attempt.
	if in.AttemptID != "" {
		w, err := s.snapshotWithoutBannerMedia(ctx)
		if err != nil {
			return GatewayStartResult{}, err
		}
		if err = customerActor(w, actor); err != nil {
			return GatewayStartResult{}, err
		}
		c := commerceState(&w)
		p := findPurchase(c, purchaseID)
		if p == nil || p.UserID != actor.ID || p.VitrineID != VitrineFromContext(ctx).ID {
			return GatewayStartResult{}, ErrNotFound
		}
		if a := currentGatewayAttempt(c, p.QuoteID); a != nil && a.ID == in.AttemptID && a.Gateway.ResponseToken != "" && (a.Status == "pending" || a.Status == "gateway-error") &&
			(a.Gateway.Provider != digipayProvider || a.Gateway.Connection.Values["environment"] != gatewayLocalLive || a.Gateway.TrackingCode != "") {
			g := a.Gateway
			if g.Provider == carbonProvider && !g.CarbonCallbackSucceeded && !in.VerifyOnly {
				return s.requestGatewaySession(ctx, actor, GatewayStartResult{AttemptID: a.ID, PaymentStatus: a.Status}, purchaseID)
			}
			result, verifyErr := s.CompleteGatewayPayment(ctx, a.Gateway.Provider, a.ID, a.Gateway.ResponseToken)
			if verifyErr != nil {
				return GatewayStartResult{}, verifyErr
			}
			switch result.Outcome {
			case "paid", "paid-credit", "paid-external-review":
				return GatewayStartResult{AttemptID: a.ID, PaymentStatus: result.Outcome}, nil
			case "pending", "verification-error", "":
				return GatewayStartResult{AttemptID: a.ID, PaymentStatus: "gateway-error", ErrorMessage: "نتیجه پرداخت هنوز قطعی نیست. اگر وجه از حساب کم شده است دوباره پرداخت نکنید و وضعیت همین سفارش را پیگیری کنید."}, nil
			}
			if in.VerifyOnly {
				return GatewayStartResult{AttemptID: a.ID, PaymentStatus: "failed"}, nil
			}
		}
	}
	if in.VerifyOnly {
		return GatewayStartResult{}, ErrInvalidMethod
	}
	stage = "save-attempt"
	result, err := s.mutateCommerceState(ctx, vitrineOperation("gateway-start:"+actor.ID, VitrineFromContext(ctx).ID), key, struct {
		PurchaseID string
		Input      GatewayStartInput
	}{purchaseID, in}, func(w Workspace) error { return customerActor(w, actor) }, func(w *Workspace, id string, now time.Time) (any, error) {
		c := commerceState(w)
		p := findPurchase(c, purchaseID)
		if p == nil || p.UserID != actor.ID || p.VitrineID != VitrineFromContext(ctx).ID {
			return nil, ErrNotFound
		}
		if p.Status == "confirmed" {
			return GatewayStartResult{PaymentStatus: "paid"}, nil
		}
		q := gatewayPendingQuote(c, p, now)
		if q == nil || !s.gatewayMethodAvailable(*w, q.PaymentMethod) || !allowsVitrineMethod(VitrineFromContext(ctx).PaymentMethodIDs, q.PaymentMethod.ID) {
			return nil, ErrInvalidMethod
		}
		if err := requirePurchaseAccess(*w, actor.ID); err != nil {
			return nil, err
		}
		previous := currentGatewayAttempt(c, q.ID)
		if previous != nil {
			if previous.Gateway.Provider == carbonProvider && previous.Gateway.VerifiedAt != nil {
				return GatewayStartResult{PaymentStatus: previous.Status}, nil
			}
			if previous.ID != in.AttemptID || gatewayBusy(previous.Gateway.StartedAt, !previous.Gateway.RequestFinished, now) ||
				gatewayBusy(previous.Gateway.VerifyStartedAt, true, now) {
				return nil, ErrConflict
			}
			prior := previous.Gateway
			if prior.Provider == carbonProvider && prior.StartedAt != nil && prior.ResponseToken == "" &&
				(!prior.RequestFinished || previous.FailureCode != errGatewayDeclined.Error()) {
				return GatewayStartResult{AttemptID: previous.ID, PaymentStatus: "gateway-error", ErrorMessage: "نتیجهٔ درخواست کربن نامشخص است. وضعیت پرداخت را از پشتیبانی پیگیری کنید."}, nil
			}
		} else if in.AttemptID != "" {
			return nil, ErrConflict
		}
		g, _ := configuredGateway(*w, q.PaymentMethod.GatewayProvider)
		if !storesAllowQuotePayment(*w, *q) || !paymentAllowsShipping(g.ShippingMethodIDs, q.Shipments) ||
			((q.PaymentMethod.GatewayProvider == digipayProvider || q.PaymentMethod.GatewayProvider == carbonProvider) && !salesPaymentStillAllowed(*w, *q)) {
			return nil, ErrInvalidMethod
		}
		description, err := GatewayTransactionDescription("order-payment", strconv.FormatInt(p.Number, 10))
		if err != nil {
			return nil, err
		}
		a, err := s.newGatewayAttempt(g, commerce.PaymentAttempt{ID: id, SourceID: id, PurchaseID: p.ID, QuoteID: q.ID, Purpose: "gateway-payment",
			MethodName: q.PaymentMethod.Name, Amount: gatewayFunds(q), Status: "pending", CreatedAt: now, UpdatedAt: now}, q.GatewayMarkup, in.RequestHost, description)
		if err != nil {
			return nil, err
		}
		a.Gateway.Plan = q.PaymentMethod.GatewayPlan
		a.Gateway.ReturnVitrineID = p.VitrineID
		closeGatewayAttempts(c, p.ID, "", "replaced_by_retry", now)
		c.PaymentAttempts = append(c.PaymentAttempts, a)
		return GatewayStartResult{AttemptID: a.ID, PaymentStatus: "pending"}, nil
	}, nil, false, func(apply func(*Workspace) error) error {
		return s.updateOrderGateway(ctx, actor, purchaseID, apply)
	})
	if err != nil {
		return GatewayStartResult{}, err
	}
	if err = json.Unmarshal(result, &out); err != nil || out.AttemptID == "" {
		return out, err
	}
	if out.PaymentStatus == "gateway-error" {
		return out, nil
	}
	stage = "open-gateway"
	return s.requestGatewaySession(ctx, actor, out, purchaseID)
}

func gatewayBusy(start *time.Time, incomplete bool, now time.Time) bool {
	return incomplete && start != nil && now.Before(start.Add(gatewayLease))
}

func (s *Service) checkoutHTTP() *http.Client {
	if s.gatewayHTTP != nil {
		return s.gatewayHTTP
	}
	return gatewayClient
}

func appendGatewayCall(a *commerce.GatewayAttempt, call commerce.GatewayCall) {
	for {
		next := call.Followup
		call.Followup = nil
		a.Calls = append(a.Calls, call)
		if next == nil {
			break
		}
		call = *next
	}
	// Preserve the request/redirect and the latest diagnostics for a repeatedly delivered callback.
	if len(a.Calls) > 32 {
		a.Calls = append(a.Calls[:2], a.Calls[len(a.Calls)-30:]...)
	}
}

func gatewayRedirectAllowed(c *commerce.State, a *commerce.PaymentAttempt, p *commerce.Purchase, now time.Time) bool {
	if a.Status != "pending" {
		return false
	}
	if a.Purpose == walletGatewayTopup {
		return now.Before(a.CreatedAt.Add(commerce.ReservationMinutes * time.Minute))
	}
	return gatewayPendingQuote(c, p, now) != nil
}

func (s *Service) updateOrderGateway(ctx context.Context, actor identity.User, purchaseID string, apply func(*Workspace) error) error {
	if purchaseID != "" {
		if repo, ok := s.repository.(interface {
			UpdateOrderGateway(context.Context, string, string, func(*Workspace) error) (bool, error)
		}); ok {
			if handled, err := repo.UpdateOrderGateway(ctx, purchaseID, actor.ID, apply); handled || err != nil {
				return err
			}
		}
	}
	return s.updateWithoutBannerMedia(ctx, apply)
}

func (s *Service) requestGatewaySession(ctx context.Context, actor identity.User, out GatewayStartResult, purchaseID string) (GatewayStartResult, error) {
	var claim *commerce.GatewayAttempt
	err := s.updateOrderGateway(ctx, actor, purchaseID, func(w *Workspace) error {
		c := commerceState(w)
		a := gatewayAttempt(c, out.AttemptID)
		if a == nil {
			return ErrNotFound
		}
		p := findPurchase(c, a.PurchaseID)
		if a.Purpose == walletGatewayTopup {
			if a.Gateway.WalletOwner != actor.ID {
				return ErrNotFound
			}
		} else {
			if p == nil || p.UserID != actor.ID {
				return ErrNotFound
			}
			if p.Status == "confirmed" {
				out.PaymentStatus = "paid"
				return nil
			}
		}
		if !gatewayRedirectAllowed(c, a, p, s.clock.Now()) {
			out.PaymentStatus = a.Status
			out.ErrorMessage = gatewayCustomerMessage(*a)
			return nil
		}
		g := a.Gateway
		if g.ResponseToken != "" {
			if g.Provider == carbonProvider {
				q := findQuote(c, a.QuoteID)
				if q == nil || !storesAllowQuotePayment(*w, *q) || !s.gatewayMethodAvailable(*w, q.PaymentMethod) || !salesPaymentStillAllowed(*w, *q) {
					return ErrInvalidMethod
				}
			}
			conn, e := s.paymentConnection(g.Connection)
			if e != nil {
				return e
			}
			out.RedirectURL = gatewayAttemptRedirect(conn, g)
			return nil
		}
		if g.StartedAt == nil && !g.RequestFinished {
			if p != nil {
				q := findQuote(c, a.QuoteID)
				if q == nil || !storesAllowQuotePayment(*w, *q) {
					return ErrInvalidMethod
				}
			}
			copy := *g
			if copy.Provider == carbonProvider {
				var ok bool
				copy.CarbonInvoice, ok = carbonInvoice(w, findQuote(c, a.QuoteID), p, &copy)
				if !ok {
					return ErrInvalidMethod
				}
			}
			now := s.clock.Now()
			g.StartedAt = &now
			if copy.Provider == torobPayProvider && copy.Connection.Values["environment"] != torobPaySimulation {
				copy.TorobOrder = torobPayOrder(w, findQuote(c, a.QuoteID), p, &copy)
			}
			if copy.Provider == digipayProvider && copy.Connection.Values["environment"] == gatewayLocalLive {
				for _, user := range w.Users {
					if user.ID == actor.ID {
						copy.DigipayPhone = normalizeDigits(strings.TrimSpace(user.Phone))
						break
					}
				}
				if q := findQuote(c, a.QuoteID); q != nil {
					pt, _ := strconv.Atoi(copy.Connection.Values["product_type"])
					for _, line := range q.Lines {
						product, err := findProduct(w, line.ProductID)
						if err != nil {
							continue
						}
						code, brand := product.PublicCode, product.BrandID
						if code == "" {
							code = product.ID
						}
						if brand == "" {
							brand = "unbranded"
						}
						copy.DigipayItems = append(copy.DigipayItems, commerce.GatewayBasketItem{ProcessCode: code, Brand: brand, ProductType: pt, Count: line.Quantity})
					}
					if len(copy.DigipayItems) != len(q.Lines) {
						copy.DigipayItems = nil
					}
				}
			}
			claim = &copy
		}
		return nil
	})
	if err != nil {
		return out, &gatewayPhaseError{phase: "claim-request", cause: err}
	}
	if claim == nil {
		return out, nil
	}
	conn, err := s.paymentConnection(claim.Connection)
	if err != nil {
		return out, err
	}
	requestCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	adapter := gatewayAdapters[claim.Provider]
	token, call, remoteErr := adapter.request(requestCtx, s.checkoutHTTP(), conn, claim)
	writeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer stop()
	err = s.updateOrderGateway(writeCtx, actor, purchaseID, func(w *Workspace) error {
		c := commerceState(w)
		a := gatewayAttempt(c, out.AttemptID)
		if a == nil {
			return ErrNotFound
		}
		now := s.clock.Now()
		annotateGatewayError(&call, remoteErr)
		appendGatewayCall(a.Gateway, call)
		a.Gateway.RequestFinished = true
		if remoteErr != nil {
			if a.Status == "pending" {
				a.Status = "gateway-error"
				a.FailureCode = remoteErr.Error()
			}
			out.PaymentStatus = a.Status
			out.ErrorMessage = gatewayCustomerMessage(*a)
			a.UpdatedAt = now
			return nil
		}
		for _, other := range c.PaymentAttempts {
			if other.ID != a.ID && other.Gateway != nil && other.Gateway.Provider == claim.Provider && other.Gateway.ResponseToken == token {
				a.FailureCode = "gateway_duplicate_session"
				if a.Status == "pending" {
					a.Status = "gateway-error"
				}
				a.Gateway.StartedAt = nil
				return nil
			}
		}
		a.Gateway.ResponseToken = token
		a.Gateway.ProviderRedirect = claim.ProviderRedirect
		a.UpdatedAt = now
		p := findPurchase(c, a.PurchaseID)
		if p != nil && p.Status == "confirmed" {
			out.PaymentStatus = "paid"
			return nil
		}
		if gatewayRedirectAllowed(c, a, p, now) {
			out.RedirectURL = gatewayAttemptRedirect(conn, a.Gateway)
			redirectURL := out.RedirectURL
			if claim.Provider == digipayProvider {
				if conn.Environment == digipaySimulation {
					redirectURL = "/payments/digipay/test"
				} else if u, e := url.Parse(out.RedirectURL); e == nil {
					redirectURL = u.Scheme + "://" + u.Host + "/<PAYMENT_PATH>"
				}
			}
			if claim.Provider == carbonProvider {
				redirectURL = "https://" + conn.CarbonRedirectHost + "/<PAYMENT_PATH>"
			}
			if claim.Provider == torobPayProvider {
				redirectURL = "/payments/torobpay/test"
				if conn.Environment != torobPaySimulation {
					redirectURL = torobPayBaseURL + "/<PAYMENT_PATH>"
				}
			}
			redirect := gatewayCall("redirect", http.MethodGet, redirectURL, nil)
			u, _ := url.Parse(claim.CallbackURL)
			redirect.Curl += " --header " + shellArgument("Referer: "+u.Scheme+"://"+u.Host+"/")
			appendGatewayCall(a.Gateway, redirect)
		}
		return nil
	})
	if err != nil {
		return out, &gatewayPhaseError{phase: "save-gateway-response", cause: err}
	}
	return out, nil
}

type GatewayReturn struct {
	VitrineID       string
	OrderNumber     string
	WalletAttemptID string
	Outcome         string
}

func (s *Service) CompleteGatewayPayment(ctx context.Context, provider, id, token string) (GatewayReturn, error) {
	return s.completeGatewayPayment(ctx, provider, id, token, nil, nil, "")
}

func (s *Service) completeGatewayPayment(ctx context.Context, provider, id, token string, dg *DigipayLiveCallback, carbonStatus *string, host string) (GatewayReturn, error) {
	if gatewayAdapters[provider] == nil {
		return GatewayReturn{}, ErrNotFound
	}
	var claim *commerce.GatewayAttempt
	var result GatewayReturn
	err := s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		c := commerceState(w)
		a := gatewayAttempt(c, id)
		if a == nil || a.Gateway.Provider != provider || a.Gateway.ResponseToken == "" ||
			carbonStatus != nil && !liveCallbackHostMatches(a.Gateway.CallbackURL, host) ||
			dg == nil && (token == "" || a.Gateway.ResponseToken != token) ||
			dg != nil && (a.Gateway.Connection.Values["environment"] != gatewayLocalLive || !s.gatewayLocalCallback || !liveCallbackHostMatches(a.Gateway.CallbackURL, host)) {
			return ErrNotFound
		}
		if a.Purpose == walletGatewayTopup && a.Gateway.WalletOwner != "" {
			result.WalletAttemptID = a.ID
			result.VitrineID = a.Gateway.ReturnVitrineID
		} else {
			p := findPurchase(c, a.PurchaseID)
			if p == nil {
				return ErrNotFound
			}
			result.OrderNumber = strconv.FormatInt(p.Number, 10)
			result.VitrineID = p.VitrineID
		}
		g := a.Gateway
		now := s.clock.Now()
		if g.Provider == digipayProvider && g.Connection.Values["environment"] == gatewayLocalLive {
			if dg != nil {
				if g.VerifiedAt != nil {
					return nil
				}
				if !recordDigipayLiveCallback(g, a, *dg, &result, now) {
					return nil
				}
				if gatewayBusy(g.VerifyStartedAt, true, now) {
					return nil
				}
				g.TrackingCode = dg.Tracking
			}
			p := findPurchase(c, a.PurchaseID)
			if g.TrackingCode == "" || g.VerifiedAt != nil {
				return nil
			}
			if gatewayPendingQuote(c, p, now) == nil || a.Status == "cancelled" ||
				currentGatewayAttempt(c, a.QuoteID) != a || requirePurchaseAccess(*w, p.UserID) != nil {
				result.Outcome = "verification-error"
				return nil
			}
		}
		if g.Provider == carbonProvider && g.VerifiedAt == nil {
			if carbonStatus != nil {
				success := *carbonStatus == "success"
				if !g.CarbonCallbackReturned || (success && !g.CarbonCallbackSucceeded) {
					call := gatewayCall("callback", http.MethodGet, CarbonCallbackPath, nil)
					message := "carbon_callback_success"
					if !success {
						message = "carbon_callback_unsuccessful"
						call.CustomerMessage = "بازگشت از کربن با وضعیت ناموفق انجام شد."
					}
					recordGatewayReply(&call, map[string]any{"success": success}, message, "")
					appendGatewayCall(g, call)
				}
				g.CarbonCallbackReturned = true
				g.CarbonCallbackSucceeded = g.CarbonCallbackSucceeded || success
			}
			if !g.CarbonCallbackSucceeded {
				result.Outcome = "pending"
				if g.CarbonCallbackReturned {
					result.Outcome = "failed"
				}
				return nil
			}
			if gatewayBusy(g.VerifyStartedAt, true, now) {
				result.Outcome = "pending"
			}
		}
		if g.VerifiedAt != nil {
			result.Outcome = a.Status
		}
		if g.VerifiedAt == nil && !gatewayBusy(g.VerifyStartedAt, true, now) {
			g.VerifyStartedAt = &now
			copy := *g
			if g.Provider == torobPayProvider {
				copy.TorobCanSettle = torobPayMaySettle(*w, a, now)
			}
			claim = &copy
		}
		return nil
	})
	if err != nil || claim == nil {
		return result, err
	}
	conn, err := s.paymentConnection(claim.Connection)
	if err != nil {
		return result, err
	}
	verifyCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer stop()
	var calls []commerce.GatewayCall
	var reference string
	adapter := gatewayAdapters[provider]
	for i := 0; i <= min(conn.VerifyRetries, 10); i++ {
		ref, call, e := adapter.verify(verifyCtx, s.checkoutHTTP(), conn, claim)
		annotateGatewayError(&call, e)
		calls = append(calls, call)
		reference, err = ref, e
		if !errors.Is(err, errGatewayTransport) || verifyCtx.Err() != nil {
			break
		}
	}
	verifyErr := err
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = s.updateWithoutBannerMedia(writeCtx, func(w *Workspace) error {
		c := commerceState(w)
		a := gatewayAttempt(c, id)
		if a == nil {
			return ErrNotFound
		}
		g := a.Gateway
		now := s.clock.Now()
		for _, call := range calls {
			appendGatewayCall(g, call)
		}
		g.VerifyStartedAt = nil
		if g.VerifiedAt != nil {
			return nil
		}
		a.UpdatedAt = now
		if verifyErr != nil {
			if a.Status != "cancelled" {
				switch {
				case errors.Is(verifyErr, errGatewayDeclined):
					notifyOrderPaymentDeclined(w, a, now)
					a.Status = "failed"
				case errors.Is(verifyErr, errGatewayPending):
					a.Status = "pending"
				default:
					a.Status = "gateway-error"
				}
				a.FailureCode = verifyErr.Error()
			}
			return nil
		}
		var settleErr error
		if g.Provider == torobPayProvider {
			settleErr = finishTorobPayPayment(w, a, reference, now)
		} else if g.Provider == digipayProvider {
			settleErr = finishDigipayPayment(w, a, reference, now)
		} else if g.Provider == carbonProvider {
			settleErr = finishCarbonPayment(w, a, reference, now)
		} else {
			settleErr = finishGatewayPayment(w, a, reference, now)
		}
		if settleErr == nil {
			result.Outcome = a.Status
		}
		return settleErr
	})
	if err != nil && verifyErr == nil {
		// Preserve the provider receipt if the atomic purchase/ledger commit failed.
		// A later callback or retry will recheck the same provider session.
		recoveryCtx, stopRecovery := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stopRecovery()
		_ = s.updateWithoutBannerMedia(recoveryCtx, func(w *Workspace) error {
			a := gatewayAttempt(commerceState(w), id)
			if a == nil || a.Gateway.VerifiedAt != nil {
				return nil
			}
			for _, call := range calls {
				appendGatewayCall(a.Gateway, call)
			}
			a.Gateway.VerifyStartedAt = nil
			a.UpdatedAt = s.clock.Now()
			if a.Status != "cancelled" {
				a.Status = "gateway-error"
				a.FailureCode = "gateway_settlement_failed"
			}
			return nil
		})
	}
	if result.Outcome == "" && verifyErr != nil {
		switch {
		case errors.Is(verifyErr, errGatewayDeclined):
			result.Outcome = "failed"
		case errors.Is(verifyErr, errGatewayPending):
			result.Outcome = "pending"
		default:
			result.Outcome = "verification-error"
		}
	}
	return result, err
}

func notifyOrderPaymentDeclined(w *Workspace, attempt *commerce.PaymentAttempt, now time.Time) {
	if attempt.Purpose == walletGatewayTopup {
		return
	}
	p := findPurchase(w.Commerce, attempt.PurchaseID)
	if p == nil || p.Status == "confirmed" || p.Status == "cancelled" || isLocalPaymentTestPurchase(w.Commerce, p) {
		return
	}
	id := hashToken(attempt.ID + ":payment-declined")
	if slices.ContainsFunc(p.Events, func(e commerce.OrderEvent) bool { return e.ID == id }) {
		return
	}
	recordPurchaseEvent(p, identity.User{}, "order.payment-declined", now)
	event := &p.Events[len(p.Events)-1]
	event.ID = id
	enqueueCustomerOrderSMS(w, *p, *event, now)
}

func finishGatewayPayment(w *Workspace, a *commerce.PaymentAttempt, reference string, now time.Time) error {
	c := commerceState(w)
	p := findPurchase(c, a.PurchaseID)
	g := a.Gateway
	userID := g.WalletOwner
	if a.Purpose != walletGatewayTopup {
		if p == nil {
			return ErrNotFound
		}
		userID = p.UserID
	} else if userID == "" {
		return ErrNotFound
	}
	g.Reference = reference
	g.VerifiedAt = &now
	a.FailureCode = ""
	if gatewaySettlementExists(c, a) {
		a.Status = "paid-external-review"
		a.FailureCode = "duplicate_gateway_payment"
		return nil
	}
	source := "gateway:" + g.Provider + ":" + g.Connection.Values["environment"] + ":" + g.ResponseToken
	lotID := a.ID + ":credit"
	if err := appendWallet(c, lotID, userID, source, "gateway-credit", a.Amount, now); err != nil {
		return err
	}
	recordVerifiedGatewayFinance(w, a, now)
	if a.Purpose == walletGatewayTopup {
		withdrawable := g.Connection.AllowWalletTopupWithdrawal
		c.CreditLots[len(c.CreditLots)-1].Withdrawable = &withdrawable
		a.Status = "paid"
		return nil
	}
	if g.Connection.Values["environment"] == "sandbox" {
		withdrawable := false
		c.CreditLots[len(c.CreditLots)-1].Withdrawable = &withdrawable
	}
	a.Status = "paid-credit"
	q := gatewayPendingQuote(c, p, now)
	if q == nil || q.ID != a.QuoteID || q.ContractVersion != 2 || q.Credit == nil || q.Credit.Status != "held" ||
		q.Total-q.Credit.Requested-creditSum(q.Credit.Funding) != a.Amount {
		return creditUnsettledGatewayMarkup(c, a, userID, source, now)
	}
	if err := requirePurchaseAccess(*w, p.UserID); err != nil {
		releaseQuote(w, q, now)
		q.Status = "invalidated"
		p.Status = "requires-reconfirmation"
		p.Reason = "وجه در کیف پول ثبت شد. شرایط فروش سفارش نیاز به بررسی دوباره دارد."
		p.Version++
		closeGatewayAttempts(c, p.ID, a.ID, "payment_credited", now)
		recordPurchaseEvent(p, identity.User{}, "order.reconfirmation-required", now)
		return creditUnsettledGatewayMarkup(c, a, userID, source, now)
	}
	q.Credit.Funding = append(q.Credit.Funding, commerce.CreditAllocation{LotID: lotID, Amount: a.Amount})
	before := messageEventIDs(*w)
	if _, err := finalizePurchase(w, identity.User{}, PurchaseAdminInput{ID: p.ID, Version: p.Version}, a.ID+":paid", now); err != nil {
		return err
	}
	if p.Status == "confirmed" {
		a.Status = "paid"
		closeGatewayAttempts(c, p.ID, a.ID, "order_paid", now)
	} else {
		closeGatewayAttempts(c, p.ID, a.ID, "payment_credited", now)
		if err := creditUnsettledGatewayMarkup(c, a, userID, source, now); err != nil {
			return err
		}
	}
	enqueueCommerceMessages(w, before, now)
	return nil
}

func creditUnsettledGatewayMarkup(c *commerce.State, a *commerce.PaymentAttempt, userID, source string, now time.Time) error {
	if a.Gateway.Markup == 0 {
		return nil
	}
	if err := appendWallet(c, a.ID+":markup-credit", userID, source+":markup", "gateway-credit", a.Gateway.Markup, now); err != nil {
		return err
	}
	if a.Gateway.Connection.Values["environment"] == "sandbox" {
		withdrawable := false
		c.CreditLots[len(c.CreditLots)-1].Withdrawable = &withdrawable
	}
	return nil
}
