package backoffice

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"slices"
	"strings"
	"time"
)

type OrderRefundInput struct {
	OrderID             string `json:"order_id,omitempty"`
	ItemID              string `json:"item_id,omitempty"`
	Quantity            int    `json:"quantity,omitempty"`
	ID                  string `json:"request_id"`
	Version             int    `json:"version"`
	Method              string `json:"method"`
	AcceptedAmountToman string `json:"accepted_amount_toman"`
	Instructions        string `json:"instructions"`
	Reason              string `json:"reason"`
}
type OrderRefundSummary struct {
	PackagingToman    string      `json:"packaging_toman"`
	ID                string      `json:"id"`
	ExternalReference string      `json:"external_reference,omitempty"`
	Method            string      `json:"method"`
	AmountToman       string      `json:"amount_toman"`
	ShippingToman     string      `json:"shipping_toman"`
	Status            string      `json:"status"`
	At                time.Time   `json:"at"`
	Withdrawal        *RefundView `json:"withdrawal,omitempty"`
	SettlementStatus  string      `json:"settlement_status,omitempty"`
}

func findCaseRefund(c *commerce.State, id string) *commerce.OrderRefund {
	for i := range c.OrderRefunds {
		if c.OrderRefunds[i].RequestID == id {
			return &c.OrderRefunds[i]
		}
	}
	return nil
}
func caseRefundSummary(c *commerce.State, f commerce.OrderRefund, financial bool) OrderRefundSummary {
	v := OrderRefundSummary{PackagingToman: commerce.Toman(f.Packaging), ID: f.ID, Method: f.Method, AmountToman: commerce.Toman(f.Amount), ShippingToman: commerce.Toman(f.Shipping), Status: "wallet-returned", At: f.At}
	if f.Method == "online" {
		v.Status = "online-completed"
		v.ExternalReference = f.ExternalReference
	}
	if f.Method == "seller-bank" {
		v.Status = "bank-completed"
		v.ExternalReference = f.ExternalReference
		v.At = f.ExternalPaidAt
	}
	if financial {
		v.SettlementStatus = f.SettlementStatus
	}
	if f.WithdrawalID != "" {
		for _, r := range c.Refunds {
			if r.ID == f.WithdrawalID {
				withdrawal := refundView(r)
				v.Withdrawal = &withdrawal
				switch r.Status {
				case "pending":
					v.Status = "bank-pending"
				case "completed":
					v.Status = "bank-completed"
				default:
					v.Status = "wallet-returned"
				}
			}
		}
	}
	return v
}
func refundDiscount(q *commerce.Quote, key string) (total, platform, seller commerce.Amount) {
	if q.Discount != nil {
		for _, a := range q.Discount.Allocations {
			if a.Key == key {
				total += a.Amount
				platform += a.Platform
				seller += a.Seller
			}
		}
	}
	return
}

func caseRefundPlan(w *Workspace, p *commerce.Purchase, r *commerce.OrderRequest) (commerce.OrderRefund, error) {
	if detailedReturn(*r) || r.Kind == "return" && (!r.GoodsReceived || !r.Inspected) || findCaseRefund(w.Commerce, r.ID) != nil {
		return commerce.OrderRefund{}, ErrConflict
	}
	return refundPlanForItems(w, p, r, r.Items)
}

func refundPlanForItems(w *Workspace, p *commerce.Purchase, r *commerce.OrderRequest, items []commerce.OrderRequestItem) (commerce.OrderRefund, error) {
	return planRefundItems(w, p, r, items, false)
}

func planRefundItems(w *Workspace, p *commerce.Purchase, r *commerce.OrderRequest, items []commerce.OrderRequestItem, direct bool) (commerce.OrderRefund, error) {
	c := w.Commerce
	f := commerce.OrderRefund{PurchaseID: p.ID, RequestID: r.ID, UserID: p.UserID, Adjustments: []commerce.RefundAdjustment{}, SettlementStatus: "review-required"}
	if p.ConfirmedAt == nil || !direct && (p.Status != "confirmed" || paymentRefundPending(c, p.ID)) || r.Status != "approved" || len(items) == 0 {
		return f, ErrConflict
	}
	q := findQuote(c, p.QuoteID)
	if q == nil || !direct && constrainedExternalPayment(c, p.QuoteID) {
		return f, ErrConflict
	}
	for _, e := range c.Entries {
		if e.Source == "order-cancel:"+p.ID {
			return f, ErrConflict
		}
	}
	for _, line := range items {
		o, item, e := sourceOrderItem(w, line.OrderID, line.ItemID)
		if e != nil {
			return f, e
		}
		var snapshot *commerce.LineSnapshot
		for i := range q.Lines {
			l := &q.Lines[i]
			if l.OfferID == line.OfferID && l.StoreID == o.StoreID {
				snapshot = l
				break
			}
		}
		if snapshot == nil || item.OfferID != snapshot.OfferID || len(line.UnitIndices) != line.Quantity {
			return f, ErrConflict
		}
		adjustment := commerce.RefundAdjustment{OrderID: o.ID, ItemID: item.ID, StoreID: o.StoreID, UnitIndices: slices.Clone(line.UnitIndices)}
		if line.Return != nil {
			adjustment.ReturnShippingPayer = line.Return.ReturnShippingPayer
		}
		seen := map[int]bool{}
		var commissionBase commerce.Amount
		for _, unit := range line.UnitIndices {
			if unit < 0 || unit >= snapshot.Quantity || seen[unit] || alreadyRefundedUnit(c, p.ID, line.OrderID, line.ItemID, unit) {
				return f, ErrConflict
			}
			seen[unit] = true
			discount, platform, seller := refundDiscount(q, fmt.Sprintf("item:%s:%03d", line.OfferID, unit))
			if discount < 0 || discount > snapshot.UnitPrice || platform+seller != discount {
				return f, ErrConflict
			}
			adjustment.Gross += snapshot.UnitPrice
			adjustment.DiscountPlatform += platform
			adjustment.DiscountSeller += seller
			adjustment.Net += snapshot.UnitPrice - discount
			if snapshot.CashUnitPrice != nil {
				commissionBase += max(0, *snapshot.CashUnitPrice-discount)
			} else if snapshot.Markup == nil {
				commissionBase += snapshot.UnitPrice - discount
			}
		}
		if snapshot.CashUnitPrice != nil || snapshot.Markup == nil {
			adjustment.CommissionBase = &commissionBase
		}
		f.Amount += adjustment.Net
		f.Adjustments = append(f.Adjustments, adjustment)
	}
	allCancelled := len(p.OrderIDs) > 0
	allUnshipped := direct && len(p.OrderIDs) > 0
	for _, id := range p.OrderIDs {
		o, _, e := liveOrder(w, id)
		if e != nil || o.Status != "cancelled" || o.DispatchedAt != nil || o.DeliveredAt != nil {
			allCancelled = false
		}
		if e != nil || o.DispatchedAt != nil || o.DeliveredAt != nil || o.Status == "shipped" || o.Status == "delivered" {
			allUnshipped = false
			continue
		}
		if !allUnshipped {
			continue
		}
		for _, item := range o.Items {
			for unit := range item.Quantity {
				if !alreadyRefundedUnit(c, p.ID, o.ID, item.ID, unit) && !slices.ContainsFunc(items, func(line commerce.OrderRequestItem) bool {
					return line.OrderID == o.ID && line.ItemID == item.ID && slices.Contains(line.UnitIndices, unit)
				}) {
					allUnshipped = false
				}
			}
		}
	}
	shippingUsed := false
	for _, other := range c.OrderRefunds {
		if other.PurchaseID == p.ID && other.ShippingIncluded {
			shippingUsed = true
		}
	}
	if r.Kind == "cancel" && (allCancelled || direct && allUnshipped) && !shippingUsed {
		f.ShippingIncluded = true
		for _, ship := range q.Shipments {
			var order string
			for _, id := range p.OrderIDs {
				o, _, _ := liveOrder(w, id)
				if o != nil && o.StoreID == ship.StoreID {
					order = o.ID
				}
			}
			if ship.PackagingFee > 0 {
				f.Packaging += ship.PackagingFee
				f.Adjustments = append(f.Adjustments, commerce.RefundAdjustment{Kind: "packaging", OrderID: order, StoreID: ship.StoreID, Gross: ship.PackagingFee, Net: ship.PackagingFee})
			}
			if ship.Method.CollectionMode == "collect" {
				continue
			}
			discount, platform, seller := refundDiscount(q, "shipping:"+ship.StoreID)
			net := ship.Method.Fee - discount
			if net < 0 {
				return f, ErrConflict
			}
			f.Shipping += net
			f.Adjustments = append(f.Adjustments, commerce.RefundAdjustment{OrderID: order, StoreID: ship.StoreID, Gross: ship.Method.Fee, DiscountPlatform: platform, DiscountSeller: seller, Net: net})
		}
		f.Amount += f.Shipping + f.Packaging
	}
	var returned commerce.Amount
	for _, other := range c.OrderRefunds {
		if other.PurchaseID == p.ID {
			returned += other.Amount
		}
	}
	if f.Amount < 0 || f.Amount > q.Total-returned {
		return f, ErrConflict
	}
	return f, nil
}

func refundOriginalSources(c *commerce.State, q *commerce.Quote, amount commerce.Amount, bank bool) ([]commerce.CreditAllocation, error) {
	if amount == 0 {
		return []commerce.CreditAllocation{}, nil
	}
	if q.Credit == nil || q.Credit.Status != "posted" || creditSum(combinedCredit(q)) != q.Total {
		return nil, ErrConflict
	}
	spent := map[string]commerce.Amount{}
	for _, f := range c.OrderRefunds {
		if f.PurchaseID == q.PurchaseID {
			for _, a := range f.OriginalSources {
				spent[a.LotID] += a.Amount
			}
		}
	}
	lots := map[string]commerce.CreditLot{}
	for _, l := range c.CreditLots {
		lots[l.ID] = l
	}
	result := []commerce.CreditAllocation{}
	for _, allocation := range combinedCredit(q) {
		lot, ok := lots[allocation.LotID]
		if !ok || lot.UserID != q.UserID {
			return nil, ErrConflict
		}
		if bank && !lot.CanWithdraw() {
			continue
		}
		free := allocation.Amount - spent[lot.ID]
		if free < 0 {
			return nil, ErrConflict
		}
		take := min(free, amount)
		if take > 0 {
			result = append(result, commerce.CreditAllocation{LotID: lot.ID, Amount: take})
			amount -= take
		}
		if amount == 0 {
			break
		}
	}
	if amount != 0 {
		if bank {
			return nil, ErrWithdrawalUnavailable
		}
		return nil, ErrConflict
	}
	return result, nil
}

func (s *Service) RefundOrderRequest(ctx context.Context, a identity.User, in OrderRefundInput, key string) (json.RawMessage, error) {
	return s.mutateCommerce(ctx, "order-refund:"+a.ID, key, in, func(w Workspace) error { return requireCommerceAdmin(w, a, CommerceRefundsResolve) }, func(w *Workspace, op string, now time.Time) (any, error) {
		a, e := currentActor(*w, a)
		if e != nil {
			return nil, e
		}
		c := commerceState(w)
		r := findOrderRequest(c, in.ID)
		if r == nil {
			return nil, ErrNotFound
		}
		p := findPurchase(c, r.PurchaseID)
		if p == nil || r.Version != in.Version {
			return nil, ErrConflict
		}
		if in.Method != "wallet" && in.Method != "bank" || strings.TrimSpace(in.Reason) == "" || !textBound(in.Reason, 1000) || !textBound(in.Instructions, 1000) {
			return nil, ErrInvalid
		}
		var line *commerce.OrderRequestItem
		var units []int
		var f commerce.OrderRefund
		if in.OrderID != "" || in.ItemID != "" || in.Quantity != 0 {
			line, e = caseReturnLine(r, in.OrderID, in.ItemID)
			if e == nil && (line.Return == nil || line.Return.Destination != "cherriva") {
				e = ErrConflict
			}
			if e == nil {
				f, units, e = selectedReturnRefund(w, p, r, line, in.Quantity)
			}
		} else {
			f, e = caseRefundPlan(w, p, r)
		}
		if e != nil {
			return nil, e
		}
		amount, e := commerce.ParseToman(normalizeDigits(in.AcceptedAmountToman))
		if e != nil || amount != f.Amount {
			return nil, ErrConflict
		}
		if in.Method == "bank" && (amount == 0 || strings.TrimSpace(in.Instructions) == "") {
			return nil, ErrInvalid
		}
		q := findQuote(c, p.QuoteID)
		sources, e := refundOriginalSources(c, q, amount, in.Method == "bank")
		if e != nil {
			return nil, e
		}
		f.ID = op
		f.Method = in.Method
		f.At = now
		f.ActorID = a.ID
		f.Reason = in.Reason
		f.OriginalSources = sources
		refundSource := "order-refund:" + r.ID
		if line != nil {
			refundSource = "order-refund:" + op
		}
		returned := []commerce.CreditAllocation{}
		if amount > 0 {
			entry := op + ":credit"
			if e = appendWallet(c, entry, p.UserID, refundSource, "order-cancel-credit", amount, now); e != nil {
				return nil, e
			}
			f.CreditEntryID = entry
			// Replace the generic credit lot with lots retaining each original restriction and FIFO age.
			if len(c.CreditLots) == 0 || c.CreditLots[len(c.CreditLots)-1].ID != entry {
				return nil, ErrConflict
			}
			c.CreditLots = c.CreditLots[:len(c.CreditLots)-1]
			for i, source := range sources {
				var original commerce.CreditLot
				for _, lot := range c.CreditLots {
					if lot.ID == source.LotID {
						original = lot
						break
					}
				}
				withdrawable := original.CanWithdraw()
				priority := original.AvailableSince()
				id := fmt.Sprintf("%s:%d", entry, i)
				c.CreditLots = append(c.CreditLots, commerce.CreditLot{ID: id, EntryID: entry, UserID: p.UserID, Source: refundSource, OriginLotID: original.ID, Amount: source.Amount, Withdrawable: &withdrawable, PriorityAt: &priority, At: now, ActorID: a.ID, Title: "بازگشت اعتبار سفارش", Description: original.Title})
				returned = append(returned, commerce.CreditAllocation{LotID: id, Amount: source.Amount})
			}
		}
		if in.Method == "bank" {
			f.WithdrawalID = op + ":withdrawal"
			c.Refunds = append(c.Refunds, commerce.RefundRequest{ID: f.WithdrawalID, PurchaseID: p.ID, RequestID: r.ID, UserID: p.UserID, Amount: amount, Instructions: strings.TrimSpace(in.Instructions), Allocations: returned, Status: "pending", Version: 1, CreatedAt: now})
		}
		if line != nil {
			for _, i := range units {
				line.Return.Units[i].RefundID = f.ID
			}
		}
		c.OrderRefunds = append(c.OrderRefunds, f)
		r.Version++
		p.Version++
		recordPurchaseEvent(p, a, "refund."+in.Method, now)
		event := &p.Events[len(p.Events)-1]
		event.ID = op
		event.RequestID = r.ID
		commerceAudit(w, op, a, "order-refund."+in.Method, r.ID, "", now)
		return caseRefundSummary(c, f, true), nil
	})
}
