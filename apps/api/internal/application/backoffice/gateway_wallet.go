package backoffice

import (
	"context"
	"encoding/json"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const walletGatewayTopup = "gateway-wallet-topup"

type WalletGatewayStartInput struct {
	MethodID    string `json:"method_id"`
	AmountToman string `json:"amount_toman"`
	RequestHost string `json:"-"`
}

type WalletGatewayTopup struct {
	ID           string    `json:"id"`
	MethodName   string    `json:"method_name"`
	AmountToman  string    `json:"amount_toman"`
	Status       string    `json:"status"`
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

func walletGatewayTopups(c *commerce.State, user string) []WalletGatewayTopup {
	out := []WalletGatewayTopup{}
	for i := len(c.PaymentAttempts) - 1; i >= 0 && len(out) < 30; i-- {
		a := c.PaymentAttempts[i]
		if a.Purpose != walletGatewayTopup || a.Gateway == nil || a.Gateway.WalletOwner != user {
			continue
		}
		out = append(out, WalletGatewayTopup{ID: a.ID, MethodName: a.MethodName, AmountToman: commerce.Toman(a.Amount), Status: a.Status, ErrorMessage: gatewayCustomerMessage(a), CreatedAt: a.CreatedAt})
	}
	return out
}

func (s *Service) onlineWalletMethods(w Workspace) []PaymentMethodInput {
	out := []PaymentMethodInput{}
	for _, m := range gatewayPaymentMethods(w) {
		g, _ := configuredGateway(w, m.GatewayProvider)
		if m.GatewayPlan == "" && g.AllowWalletTopup && s.gatewayAvailable(w, g.Provider) {
			out = append(out, methodInput(m))
		}
	}
	return out
}

func (s *Service) StartWalletGatewayPayment(ctx context.Context, actor identity.User, in WalletGatewayStartInput, key string) (GatewayStartResult, error) {
	ctx = s.observeContext(ctx)
	site := VitrineFromContext(ctx)
	amount, err := commerce.ParseToman(normalizeDigits(in.AmountToman))
	if err != nil || amount <= 0 {
		return GatewayStartResult{}, ErrInvalid
	}
	raw, err := s.mutateCommerce(ctx, vitrineOperation("gateway-wallet:"+actor.ID, site.ID), key, in, func(w Workspace) error { return customerActor(w, actor) }, func(w *Workspace, id string, now time.Time) (any, error) {
		if err := requirePurchaseAccess(*w, actor.ID); err != nil {
			return nil, err
		}
		for _, m := range gatewayPaymentMethods(*w) {
			if m.ID != in.MethodID || !allowsVitrineMethod(site.PaymentMethodIDs, m.ID) {
				continue
			}
			g, _ := configuredGateway(*w, m.GatewayProvider)
			if m.GatewayPlan != "" || !g.AllowWalletTopup || !s.gatewayAvailable(*w, g.Provider) || amount < m.Min || (m.Max > 0 && amount > m.Max) {
				return nil, ErrInvalidMethod
			}
			description, err := GatewayTransactionDescription("wallet-topup", "")
			if err != nil {
				return nil, err
			}
			a, err := s.newGatewayAttempt(g, commerce.PaymentAttempt{ID: id, SourceID: id, Purpose: walletGatewayTopup, MethodName: m.Name,
				Amount: amount, Status: "pending", CreatedAt: now, UpdatedAt: now}, 0, in.RequestHost, description)
			if err != nil {
				return nil, err
			}
			a.Gateway.WalletOwner = actor.ID
			a.Gateway.ReturnVitrineID = site.ID
			c := commerceState(w)
			c.PaymentAttempts = append(c.PaymentAttempts, a)
			return GatewayStartResult{AttemptID: a.ID, PaymentStatus: a.Status}, nil
		}
		return nil, ErrInvalidMethod
	})
	if err != nil {
		return GatewayStartResult{}, err
	}
	var out GatewayStartResult
	if err = json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	return s.requestGatewaySession(ctx, actor, out, "")
}
