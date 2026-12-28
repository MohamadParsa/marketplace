package backoffice

import (
	"slices"
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type PaymentRefundSource struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	PaidToman   string `json:"paid_toman"`
	RefundToman string `json:"refund_toman"`
}

type PaymentRefundPreview struct {
	Version                  int                   `json:"version"`
	OrderNumber              string                `json:"order_number"`
	RefundableToman          string                `json:"refundable_toman"`
	WalletToman              string                `json:"wallet_toman"`
	OnlineToman              string                `json:"online_toman"`
	GatewayToWalletToman     string                `json:"gateway_to_wallet_toman"`
	OnlineAvailable          bool                  `json:"online_available"`
	RefundWalletWithdrawable bool                  `json:"refund_wallet_withdrawable"`
	Reason                   string                `json:"reason,omitempty"`
	Sources                  []PaymentRefundSource `json:"sources"`
	History                  []PaymentRefundView   `json:"history"`
}

func findPaymentRefund(c *commerce.State, id string) *commerce.PaymentRefund {
	for i := range c.PaymentRefunds {
		if c.PaymentRefunds[i].ID == id {
			return &c.PaymentRefunds[i]
		}
	}
	return nil
}

func paymentRefundPending(c *commerce.State, purchaseID string) bool {
	for _, f := range c.PaymentRefunds {
		if f.PurchaseID == purchaseID && f.Status == "pending" {
			return true
		}
	}
	return false
}

func paymentRefundExists(c *commerce.State, purchaseID string) bool {
	for _, f := range c.PaymentRefunds {
		if f.PurchaseID == purchaseID && f.Status != "failed" {
			return true
		}
	}
	return false
}

func fulfillmentHasPaymentRefund(c *commerce.State, purchaseID, orderID string) bool {
	if c == nil {
		return false
	}
	for _, refund := range c.PaymentRefunds {
		if refund.PurchaseID == purchaseID && refund.Status != "failed" && slices.ContainsFunc(refund.Result.Adjustments, func(line commerce.RefundAdjustment) bool { return line.OrderID == orderID && len(line.UnitIndices) > 0 }) {
			return true
		}
	}
	return false
}

func alreadyRefundedUnit(c *commerce.State, purchaseID, orderID, itemID string, index int) bool {
	for _, refund := range c.OrderRefunds {
		if refund.PurchaseID != purchaseID {
			continue
		}
		for _, line := range refund.Adjustments {
			if line.OrderID == orderID && line.ItemID == itemID && slices.Contains(line.UnitIndices, index) {
				return true
			}
		}
	}
	return false
}

func receivedRefundUnit(c *commerce.State, purchaseID string, line *commerce.OrderRequestItem, unit int) (bool, string) {
	for _, request := range c.OrderRequests {
		if request.PurchaseID != purchaseID || request.Kind != "return" || request.Status != "approved" {
			continue
		}
		for _, item := range request.Items {
			if item.OrderID != line.OrderID || item.ItemID != line.ItemID || !slices.Contains(item.UnitIndices, unit) {
				continue
			}
			if item.Return == nil && request.GoodsReceived && request.Inspected {
				return true, ""
			}
			if item.Return != nil && item.Return.Destination == "cherriva" {
				for _, received := range item.Return.Units {
					if received.Index == unit && returnUnitAvailable(received) {
						return true, item.Return.ReturnShippingPayer
					}
				}
			}
		}
	}
	return false, ""
}

func payableRefundItems(w *Workspace, p *commerce.Purchase) []commerce.OrderRequestItem {
	var lines []commerce.OrderRequestItem
	for _, order := range w.Orders {
		if !slices.Contains(p.OrderIDs, order.ID) {
			continue
		}
		shipped := order.DispatchedAt != nil || order.DeliveredAt != nil || order.Status == "shipped" || order.Status == "delivered"
		for _, item := range order.Items {
			line := commerce.OrderRequestItem{OrderID: order.ID, ItemID: item.ID, OfferID: item.OfferID}
			for unit := range item.Quantity {
				if alreadyRefundedUnit(w.Commerce, p.ID, order.ID, item.ID, unit) {
					continue
				}
				if shipped {
					received, payer := receivedRefundUnit(w.Commerce, p.ID, &line, unit)
					if !received {
						continue
					}
					if line.Return == nil {
						line.Return = &commerce.ReturnLine{ReturnShippingPayer: payer}
					}
				}
				line.UnitIndices = append(line.UnitIndices, unit)
			}
			line.Quantity = len(line.UnitIndices)
			if line.Quantity > 0 {
				lines = append(lines, line)
			}
		}
	}
	return lines
}

func paidRefundAttempt(c *commerce.State, p *commerce.Purchase) *commerce.PaymentAttempt {
	for i := range c.PaymentAttempts {
		a := &c.PaymentAttempts[i]
		if a.PurchaseID == p.ID && a.QuoteID == p.QuoteID && a.Status == "paid" && a.Gateway != nil && a.Gateway.VerifiedAt != nil {
			return a
		}
	}
	return nil
}

func allocatePaymentRefund(w *Workspace, p *commerce.Purchase, q *commerce.Quote, f *commerce.PaymentRefund, view *PaymentRefundPreview) (*commerce.PaymentAttempt, error) {
	c := w.Commerce
	a := paidRefundAttempt(c, p)
	used := map[string]commerce.Amount{}
	var principalReturned, gatewayReturned, markupReturned commerce.Amount
	for _, prior := range c.OrderRefunds {
		if prior.PurchaseID != p.ID {
			continue
		}
		principalReturned += prior.Amount
		for _, allocation := range prior.OriginalSources {
			used[allocation.LotID] += allocation.Amount
		}
	}
	for _, prior := range c.PaymentRefunds {
		if prior.PurchaseID != p.ID || prior.Status != "completed" {
			continue
		}
		if a != nil && prior.AttemptID == a.ID {
			gatewayReturned += prior.GatewayCounted
			markupReturned += prior.OnlineAmount + prior.GatewayToWallet - prior.GatewayCounted
		}
	}
	var gatewayPaid, markup commerce.Amount
	var gatewayLot string
	var allocations []commerce.CreditAllocation
	if q.Credit != nil && q.Credit.Status == "posted" {
		allocations = combinedCredit(q)
	}
	if a != nil {
		f.AttemptID, f.Provider, f.ProviderName = a.ID, a.Gateway.Provider, a.MethodName
		if f.ProviderName == "" {
			f.ProviderName = q.PaymentMethod.Name
		}
		gatewayPaid = a.Amount
		gatewayLot = a.ID + ":credit"
		gatewayReturned = max(gatewayReturned, used[gatewayLot])
		if f.Result.Amount > 0 && f.Result.Amount == q.Total-principalReturned {
			markup = max(0, a.Gateway.Markup-markupReturned)
		}
		f.GatewayCounted = min(f.Result.Amount, max(0, gatewayPaid-gatewayReturned))
		if f.GatewayCounted > 0 {
			for _, allocation := range allocations {
				if allocation.LotID == gatewayLot {
					f.Result.OriginalSources = append(f.Result.OriginalSources, commerce.CreditAllocation{LotID: gatewayLot, Amount: f.GatewayCounted})
					break
				}
			}
		}
		f.GatewayToWallet = f.GatewayCounted + markup
		if settings, ok := configuredGateway(*w, f.Provider); ok {
			f.Withdrawable = settings.RefundWalletWithdrawable
			view.OnlineAvailable = settings.OnlineRefundEnabled && onlineRefundEligible(w, p, a, *f, q)
		}
		view.Sources = append(view.Sources, PaymentRefundSource{Kind: "gateway", Name: f.ProviderName, PaidToman: commerce.Toman(gatewayPaid + a.Gateway.Markup), RefundToman: commerce.Toman(f.GatewayToWallet)})
	}
	left := f.Result.Amount - f.GatewayCounted
	lots := map[string]commerce.CreditLot{}
	for _, lot := range c.CreditLots {
		if lot.UserID == p.UserID {
			lots[lot.ID] = lot
		}
	}
	var walletPaid, bankPaid, walletReturn, bankReturn commerce.Amount
	for _, allocation := range allocations {
		if allocation.LotID == gatewayLot {
			continue
		}
		lot, ok := lots[allocation.LotID]
		if !ok {
			return a, ErrConflict
		}
		bank := false
		if q.PaymentMethod.Kind == "card-transfer" && q.Credit != nil {
			bank = slices.ContainsFunc(q.Credit.Funding, func(funding commerce.CreditAllocation) bool { return funding.LotID == lot.ID })
		}
		available := allocation.Amount - used[lot.ID]
		if available < 0 {
			return a, ErrConflict
		}
		take := min(available, left)
		if bank {
			bankPaid += allocation.Amount
			bankReturn += take
		} else {
			walletPaid += allocation.Amount
			walletReturn += take
		}
		if take > 0 {
			f.WalletSources = append(f.WalletSources, commerce.CreditAllocation{LotID: lot.ID, Amount: take})
			f.Result.OriginalSources = append(f.Result.OriginalSources, commerce.CreditAllocation{LotID: lot.ID, Amount: take})
			left -= take
		}
	}
	if left != 0 {
		return a, ErrConflict
	}
	f.WalletPrincipal = walletReturn + bankReturn
	if walletPaid != 0 {
		view.Sources = append(view.Sources, PaymentRefundSource{Kind: "wallet", Name: "موجودی کیف پول", PaidToman: commerce.Toman(walletPaid), RefundToman: commerce.Toman(walletReturn)})
	}
	if bankPaid != 0 {
		view.Sources = append(view.Sources, PaymentRefundSource{Kind: "card-transfer", Name: q.PaymentMethod.Name, PaidToman: commerce.Toman(bankPaid), RefundToman: commerce.Toman(bankReturn)})
	}
	view.RefundWalletWithdrawable = f.Withdrawable
	view.RefundableToman = commerce.Toman(f.WalletPrincipal + f.GatewayToWallet)
	view.WalletToman = commerce.Toman(f.WalletPrincipal)
	view.GatewayToWalletToman = commerce.Toman(f.GatewayToWallet)
	if view.OnlineAvailable {
		view.OnlineToman = view.GatewayToWalletToman
	}
	return a, nil
}

func previewPaymentRefund(w *Workspace, p *commerce.Purchase) (PaymentRefundPreview, commerce.PaymentRefund, error) {
	view := PaymentRefundPreview{Version: p.Version, OrderNumber: strconv.FormatInt(p.Number, 10), RefundableToman: "0", WalletToman: "0", OnlineToman: "0", GatewayToWalletToman: "0", Sources: []PaymentRefundSource{}, History: []PaymentRefundView{}}
	var f commerce.PaymentRefund
	c := commerceState(w)
	for _, prior := range c.PaymentRefunds {
		if prior.PurchaseID == p.ID {
			view.History = append(view.History, paymentRefundView(prior))
		}
	}
	if p.ConfirmedAt == nil {
		view.Reason = "پرداخت این سفارش قطعی نشده است."
		return view, f, nil
	}
	q := findQuote(c, p.QuoteID)
	if q == nil {
		return view, f, ErrConflict
	}
	if paymentRefundPending(c, p.ID) {
		_, _ = allocatePaymentRefund(w, p, q, &f, &view)
		view.Reason = "استرداد قبلی در انتظار نتیجه است."
		return view, f, nil
	}
	items := payableRefundItems(w, p)
	if len(items) == 0 {
		_, _ = allocatePaymentRefund(w, p, q, &f, &view)
		view.Reason = "قلم قابل استرداد باقی نمانده یا دریافت و تأیید مرجوعی ثبت نشده است."
		return view, f, nil
	}
	plan, err := planRefundItems(w, p, &commerce.OrderRequest{Status: "approved", Kind: "cancel"}, items, true)
	if err != nil {
		view.Reason = "مانده یا سابقهٔ پرداخت اجازهٔ استرداد جدید نمی‌دهد."
		return view, f, nil
	}
	f = commerce.PaymentRefund{PurchaseID: p.ID, Result: plan}
	if _, err = allocatePaymentRefund(w, p, q, &f, &view); err != nil {
		view.OnlineAvailable = false
		view.Reason = "منشأ همهٔ مبالغ این سفارش قابل تطبیق نیست."
	}
	return view, f, nil
}
