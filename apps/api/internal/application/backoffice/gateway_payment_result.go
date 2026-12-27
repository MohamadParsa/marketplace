package backoffice

import (
	"context"
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type OrderPaymentResult struct {
	OrderNumber         string             `json:"order_number"`
	Status              string             `json:"status"`
	TrackingNumber      string             `json:"tracking_number,omitempty"`
	GatewayMessage      string             `json:"gateway_message,omitempty"`
	VerificationPending bool               `json:"verification_pending,omitempty"`
	AnalyticsPurchase   *PurchaseAnalytics `json:"analytics_purchase,omitempty"`
}

// ReadOrderPaymentResult reports the selected attempt, even if the order was later paid in a different attempt.
func (s *Service) ReadOrderPaymentResult(ctx context.Context, actor identity.User, number, attemptID string) (OrderPaymentResult, error) {
	var result OrderPaymentResult
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return result, err
	}
	if err = customerActor(w, actor); err != nil {
		return result, err
	}
	c := commerceState(&w)
	a := gatewayAttempt(c, attemptID)
	if a == nil || a.Purpose != "gateway-payment" {
		return result, ErrNotFound
	}
	p := findPurchase(c, a.PurchaseID)
	if p == nil || p.UserID != actor.ID || !vitrineMayReadPurchase(ctx, p.VitrineID) || strconv.FormatInt(p.Number, 10) != number {
		return result, ErrNotFound
	}
	g := a.Gateway
	result.OrderNumber, result.Status = number, a.Status
	result.GatewayMessage = gatewayCustomerMessage(*a)
	result.VerificationPending = a.Status == "gateway-error" && g.ResponseToken != "" && g.VerifiedAt == nil
	if g.VerifiedAt != nil {
		result.TrackingNumber = g.Reference
		if a.Status == "paid" && a.QuoteID == p.QuoteID {
			result.AnalyticsPurchase = paidPurchaseAnalytics(w, *p, findQuote(c, p.QuoteID))
		}
	}
	return result, nil
}
