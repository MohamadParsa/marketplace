package backoffice

import (
	"context"
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type GatewayPaymentDetails struct {
	Provider      string `json:"provider"`
	ProviderName  string `json:"provider_name"`
	OrderNumber   string `json:"order_number"`
	RequestToken  string `json:"request_token"`
	ResponseToken string `json:"response_token,omitempty"`
	Reference     string `json:"reference,omitempty"`
	ClosedReason  string `json:"closed_reason,omitempty"`
	Message       string `json:"message,omitempty"`
}

func addGatewayPaymentDetails(c *commerce.State, p commerce.Purchase, v *PurchaseView) {
	for i := range v.PaymentAttempts {
		view := &v.PaymentAttempts[i]
		a := gatewayAttempt(c, view.ID)
		if a == nil {
			continue
		}
		g := a.Gateway
		provider, _ := gatewayProviderDefinition(g.Provider)
		d := GatewayPaymentDetails{Provider: g.Provider, ProviderName: provider.Name, OrderNumber: strconv.FormatInt(p.Number, 10),
			RequestToken: g.RequestToken, ResponseToken: g.ResponseToken, Reference: g.Reference, ClosedReason: g.ClosedReason}
		if g.Provider == carbonProvider {
			d.ResponseToken = ""
		}
		for j := len(g.Calls) - 1; j >= 0; j-- {
			if g.Calls[j].Message != "" {
				d.Message = g.Calls[j].Message
				break
			}
		}
		view.Gateway = &d
	}
}

func (s *Service) GatewayDiagnostics(ctx context.Context, actor identity.User, id, attemptID string) ([]commerce.GatewayCall, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return nil, err
	}
	a, err := orderWorkspaceActor(w, actor)
	if err != nil {
		return nil, err
	}
	if !allowsAction(a, CommerceDepositsRead) {
		return nil, ErrForbidden
	}
	p, err := requestPurchase(&w, id)
	if err != nil {
		return nil, err
	}
	attempt := gatewayAttempt(commerceState(&w), attemptID)
	if attempt == nil || attempt.PurchaseID != p.ID {
		return nil, ErrNotFound
	}
	return append([]commerce.GatewayCall{}, attempt.Gateway.Calls...), nil
}
