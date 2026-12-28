package backoffice

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type PaymentRefundInput struct {
	Version     int    `json:"version"`
	Method      string `json:"method"`
	Reason      string `json:"reason"`
	AmountToman string `json:"amount_toman"`
	OnlineToman string `json:"online_toman"`
}

type PaymentRefundView struct {
	ID                string    `json:"id"`
	Method            string    `json:"method"`
	Status            string    `json:"status"`
	Provider          string    `json:"provider,omitempty"`
	ProviderReference string    `json:"provider_reference,omitempty"`
	WalletToman       string    `json:"wallet_toman"`
	OnlineToman       string    `json:"online_toman"`
	At                time.Time `json:"at"`
}

func paymentRefundView(f commerce.PaymentRefund) PaymentRefundView {
	return PaymentRefundView{ID: f.ID, Method: f.Method, Status: f.Status, Provider: f.ProviderName,
		ProviderReference: f.ProviderRef, WalletToman: commerce.Toman(f.WalletPrincipal + f.GatewayToWallet), OnlineToman: commerce.Toman(f.OnlineAmount), At: f.UpdatedAt}
}

func authorizePaymentRefund(w Workspace, a identity.User) error {
	if err := requireCommerceAdmin(w, a, CommerceOrdersRead); err != nil {
		return err
	}
	return requireCommerceAdmin(w, a, CommerceRefundsResolve)
}

func (s *Service) ReadPaymentRefund(ctx context.Context, a identity.User, id string) (PaymentRefundPreview, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return PaymentRefundPreview{}, err
	}
	if err = authorizePaymentRefund(w, a); err != nil {
		return PaymentRefundPreview{}, err
	}
	p, err := requestPurchase(&w, id)
	if err != nil {
		return PaymentRefundPreview{}, err
	}
	preview, _, err := previewPaymentRefund(&w, p)
	return preview, err
}

func (s *Service) StartPaymentRefund(ctx context.Context, a identity.User, id string, in PaymentRefundInput, key string) (PaymentRefundView, error) {
	if (in.Method != "wallet" && in.Method != "online") || strings.TrimSpace(in.Reason) == "" || !textBound(in.Reason, 1000) {
		return PaymentRefundView{}, ErrInvalid
	}
	var submitted bool
	raw, err := s.mutateCommerceState(ctx, "payment-refund:"+a.ID, key, struct {
		Purchase string
		Input    PaymentRefundInput
	}{id, in},
		func(w Workspace) error { return authorizePaymentRefund(w, a) }, func(w *Workspace, refundID string, now time.Time) (any, error) {
			p, err := requestPurchase(w, id)
			if err != nil {
				return nil, err
			}
			preview, f, err := previewPaymentRefund(w, p)
			if err != nil {
				return nil, err
			}
			if in.Version != p.Version || preview.Reason != "" || preview.RefundableToman == "0" || in.AmountToman != preview.RefundableToman {
				return nil, ErrConflict
			}
			if in.Method == "online" {
				if !preview.OnlineAvailable || in.OnlineToman != preview.OnlineToman {
					return nil, ErrInvalidMethod
				}
				f.OnlineAmount, f.GatewayToWallet = f.GatewayToWallet, 0
				if f.Provider == torobPayProvider {
					attempt := paidRefundAttempt(w.Commerce, p)
					if attempt == nil {
						return nil, ErrConflict
					}
					f.ProviderAction, f.ProviderTarget, _ = torobRefundRequest(w, p, attempt, findQuote(w.Commerce, p.QuoteID), f, f.OnlineAmount)
					if f.ProviderAction == "" {
						return nil, ErrInvalidMethod
					}
				}
			}
			f.ID, f.Method, f.Reason, f.ActorID = refundID, in.Method, strings.TrimSpace(in.Reason), a.ID
			f.CreatedAt, f.UpdatedAt, f.Status = now, now, "pending"
			if in.Method == "wallet" {
				if err = finishPaymentRefund(w, p, &f, now); err != nil {
					return nil, err
				}
			} else {
				p.Version++
				recordPurchaseEvent(p, a, "refund.online-pending", now)
				commerceAudit(w, refundID, a, "payment-refund.submit", p.ID, f.Reason, now)
				submitted = true
			}
			w.Commerce.PaymentRefunds = append(w.Commerce.PaymentRefunds, f)
			return paymentRefundView(f), nil
		}, nil, false)
	if err != nil {
		return PaymentRefundView{}, err
	}
	var result PaymentRefundView
	if err = json.Unmarshal(raw, &result); err != nil {
		return result, err
	}
	if result.Method == "online" {
		return s.resolvePaymentRefund(ctx, a, id, result.ID, submitted)
	}
	return result, nil
}

// Rechecking never issues a refund request again. Even a transport timeout is
// an unknown result until the original request is found at the provider.
func (s *Service) CheckPaymentRefund(ctx context.Context, a identity.User, purchaseID, id string) (PaymentRefundView, error) {
	return s.resolvePaymentRefund(ctx, a, purchaseID, id, false)
}

func (s *Service) resolvePaymentRefund(ctx context.Context, actor identity.User, purchaseID, id string, submit bool) (PaymentRefundView, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return PaymentRefundView{}, err
	}
	if err := authorizePaymentRefund(w, actor); err != nil {
		return PaymentRefundView{}, err
	}
	return s.reconcilePaymentRefund(ctx, w, purchaseID, id, submit)
}

func (s *Service) reconcilePaymentRefund(ctx context.Context, w Workspace, purchaseID, id string, submit bool) (PaymentRefundView, error) {
	p, err := requestPurchase(&w, purchaseID)
	if err != nil {
		return PaymentRefundView{}, err
	}
	f := findPaymentRefund(w.Commerce, id)
	if f == nil || f.PurchaseID != p.ID {
		return PaymentRefundView{}, ErrNotFound
	}
	if f.Status != "pending" {
		return paymentRefundView(*f), nil
	}
	attempt := paidRefundAttempt(w.Commerce, p)
	if attempt == nil || attempt.ID != f.AttemptID {
		return paymentRefundView(*f), ErrConflict
	}
	result := s.gatewayRefundResult(ctx, w, p, attempt, *f, submit)
	if result.status == "pending" && (result.reference == "" || result.reference == f.ProviderRef) {
		return paymentRefundView(*f), nil
	}
	var view PaymentRefundView
	// Capture the outcome even if the request's client disconnects after the gateway call.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = s.updateCommerceWorkspace(saveCtx, nil, func(w *Workspace) error {
		p, err := requestPurchase(w, purchaseID)
		if err != nil {
			return err
		}
		f := findPaymentRefund(w.Commerce, id)
		if f == nil || f.PurchaseID != p.ID {
			return ErrNotFound
		}
		if f.Status != "pending" {
			view = paymentRefundView(*f)
			return nil
		}
		if result.reference != "" {
			f.ProviderRef = result.reference
		}
		f.UpdatedAt = s.clock.Now()
		switch result.status {
		case "completed":
			if err = finishPaymentRefund(w, p, f, f.UpdatedAt); err != nil {
				return err
			}
		case "failed":
			f.Status = "failed"
			p.Version++
			recordPurchaseEvent(p, identity.User{ID: f.ActorID}, "refund.online-failed", f.UpdatedAt)
		}
		view = paymentRefundView(*f)
		return nil
	})
	return view, err
}

func finishPaymentRefund(w *Workspace, p *commerce.Purchase, f *commerce.PaymentRefund, now time.Time) error {
	c := w.Commerce
	origin := commerce.RefundCreditOrigin{RefundID: f.ID, PurchaseID: p.ID, OrderNumber: p.Number}
	immutableLots := map[string]commerce.CreditLot{}
	for _, lot := range c.CreditLots {
		if lot.UserID == p.UserID {
			immutableLots[lot.ID] = lot
		}
	}
	for i, allocation := range f.WalletSources {
		original, found := immutableLots[allocation.LotID]
		if !found {
			return ErrConflict
		}
		entry := fmt.Sprintf("%s:wallet:%d", f.ID, i)
		if err := appendWallet(c, entry, p.UserID, entry, "order-cancel-credit", allocation.Amount, now); err != nil {
			return err
		}
		newLot := &c.CreditLots[len(c.CreditLots)-1]
		withdrawable, priority := original.CanWithdraw(), original.AvailableSince()
		newLot.OriginLotID, newLot.Withdrawable, newLot.PriorityAt = original.ID, &withdrawable, &priority
		newLot.RefundOrigin, newLot.ActorID, newLot.Title = &origin, f.ActorID, "بازگشت سهم کیف پول سفارش"
	}
	if f.GatewayToWallet > 0 {
		entry := f.ID + ":gateway-wallet"
		if err := appendWallet(c, entry, p.UserID, entry, "order-gateway-refund-credit", f.GatewayToWallet, now); err != nil {
			return err
		}
		newLot := &c.CreditLots[len(c.CreditLots)-1]
		gatewayOrigin := origin
		gatewayOrigin.GatewayProvider, gatewayOrigin.GatewayName, gatewayOrigin.PaymentAttemptID = f.Provider, f.ProviderName, f.AttemptID
		newLot.RefundOrigin, newLot.Withdrawable, newLot.ActorID, newLot.Title = &gatewayOrigin, &f.Withdrawable, f.ActorID, "استرداد درگاه به کیف پول"
	}
	f.Status, f.UpdatedAt = "completed", now
	f.Result.ID, f.Result.ActorID, f.Result.At, f.Result.Reason = f.ID, f.ActorID, now, f.Reason
	f.Result.Method, f.Result.ExternalReference = f.Method, f.ProviderRef
	f.Result.GatewayMarkup = f.OnlineAmount + f.GatewayToWallet - f.GatewayCounted
	c.OrderRefunds = append(c.OrderRefunds, f.Result)
	linkRefundReturnUnits(c, f)
	p.Version++
	actor := identity.User{ID: f.ActorID}
	recordPurchaseEvent(p, actor, "refund."+f.Method, now)
	p.Events[len(p.Events)-1].Reason = "استرداد سفارش " + strconv.FormatInt(p.Number, 10)
	commerceAudit(w, f.ID, actor, "payment-refund."+f.Method, p.ID, f.Reason, now)
	return nil
}

func linkRefundReturnUnits(c *commerce.State, f *commerce.PaymentRefund) {
	for i := range c.OrderRequests {
		r := &c.OrderRequests[i]
		if r.PurchaseID != f.PurchaseID || r.Status != "approved" || r.Kind != "return" {
			continue
		}
		for j := range r.Items {
			line := &r.Items[j]
			if line.Return == nil {
				continue
			}
			for k := range line.Return.Units {
				u := &line.Return.Units[k]
				if !returnUnitAvailable(*u) {
					continue
				}
				for _, refunded := range f.Result.Adjustments {
					if refunded.OrderID == line.OrderID && refunded.ItemID == line.ItemID {
						for _, index := range refunded.UnitIndices {
							if u.Index == index {
								u.RefundID = f.ID
								r.Version++
								break
							}
						}
					}
				}
			}
		}
	}
}
