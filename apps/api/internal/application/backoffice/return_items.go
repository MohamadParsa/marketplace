package backoffice

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

type ReturnItemInput struct {
	RequestID                string `json:"request_id"`
	Version                  int    `json:"version"`
	OrderID                  string `json:"order_id"`
	ItemID                   string `json:"item_id"`
	Action                   string `json:"action"`
	Quantity                 int    `json:"quantity,omitempty"`
	Reason                   string `json:"reason"`
	Destination              string `json:"destination,omitempty"`
	Condition                string `json:"condition,omitempty"`
	Reference                string `json:"reference,omitempty"`
	PaidDate                 string `json:"paid_date,omitempty"`
	AmountToman              string `json:"amount_toman,omitempty"`
	OfferID                  string `json:"offer_id,omitempty"`
	ReturnShippingPayer      string `json:"return_shipping_payer,omitempty"`
	ReplacementShippingPayer string `json:"replacement_shipping_payer,omitempty"`
	SupplyCostToman          string `json:"supply_cost_toman,omitempty"`
	ShippingMethod           string `json:"shipping_method,omitempty"`
}

type ReturnOfferOption struct {
	ID    string `json:"id"`
	Store string `json:"store"`
	Stock int    `json:"stock"`
}

type ReturnUnitView struct {
	Number            int    `json:"number"`
	Received          bool   `json:"received"`
	Condition         string `json:"condition,omitempty"`
	RefundStatus      string `json:"refund_status,omitempty"`
	ReplacementNumber string `json:"replacement_number,omitempty"`
	ReplacementStatus string `json:"replacement_status,omitempty"`
	DispatchReference string `json:"dispatch_reference,omitempty"`
	ForwardTracking   string `json:"forward_tracking,omitempty"`
	ForwardReceived   bool   `json:"forward_received,omitempty"`
}

type ReturnItemView struct {
	Destination              string                `json:"destination,omitempty"`
	ReturnTracking           string                `json:"return_tracking,omitempty"`
	ReturnShippingPayer      string                `json:"return_shipping_payer,omitempty"`
	ReplacementShippingPayer string                `json:"replacement_shipping_payer,omitempty"`
	AllowedActions           []string              `json:"allowed_actions"`
	Units                    []ReturnUnitView      `json:"units"`
	Offers                   []ReturnOfferOption   `json:"offers,omitempty"`
	RefundPreviews           []ReturnRefundPreview `json:"refund_previews,omitempty"`
}

type ReturnRefundPreview struct {
	Quantity int    `json:"quantity"`
	Amount   string `json:"amount_toman"`
	CanBank  bool   `json:"can_bank"`
}

func detailedReturn(r commerce.OrderRequest) bool {
	return r.ReceiptByItem || slices.ContainsFunc(r.Items, func(line commerce.OrderRequestItem) bool { return line.Return != nil })
}

func caseReturnLine(r *commerce.OrderRequest, order, item string) (*commerce.OrderRequestItem, error) {
	if r.Kind == "return" {
		for i := range r.Items {
			line := &r.Items[i]
			if line.OrderID == order && line.ItemID == item {
				return line, nil
			}
		}
	}
	return nil, ErrNotFound
}

func acceptedReturnUnit(u commerce.ReturnUnit) bool {
	return u.ReceivedAt != nil && (u.Condition == "sellable" || u.Condition == "defective")
}

func returnUnitAvailable(u commerce.ReturnUnit) bool {
	return acceptedReturnUnit(u) && u.RefundID == "" && u.ReplacementID == "" && u.DispatchReference == ""
}

func returnUnitSelection(line *commerce.ReturnLine, count int, eligible func(commerce.ReturnUnit) bool) ([]int, error) {
	if line == nil || count < 1 || count > len(line.Units) {
		return nil, ErrInvalid
	}
	var indices []int
	for i, unit := range line.Units {
		if eligible(unit) {
			indices = append(indices, i)
			if len(indices) == count {
				return indices, nil
			}
		}
	}
	return nil, ErrConflict
}

func selectedReturnRefund(w *Workspace, p *commerce.Purchase, r *commerce.OrderRequest, line *commerce.OrderRequestItem, quantity int) (commerce.OrderRefund, []int, error) {
	units, err := returnUnitSelection(line.Return, quantity, returnUnitAvailable)
	if err != nil {
		return commerce.OrderRefund{}, nil, err
	}
	selected := *line
	selected.Quantity = quantity
	selected.UnitIndices = make([]int, 0, quantity)
	for _, i := range units {
		selected.UnitIndices = append(selected.UnitIndices, line.Return.Units[i].Index)
	}
	f, err := refundPlanForItems(w, p, r, []commerce.OrderRequestItem{selected})
	return f, units, err
}

func returnItemActions(w *Workspace, a identity.User, r commerce.OrderRequest, o orders.Order, line commerce.OrderRequestItem) []string {
	actions := []string{}
	if r.Status == "rejected" || r.GoodsReceived {
		return actions
	}
	admin := canReviewOrderRequest(a)
	seller := a.Surface == identity.SurfaceSeller && canOrderOperate(*w, a, o.StoreID)
	if line.Return == nil {
		if admin {
			return append(actions, "assign")
		}
		return actions
	}
	target := line.Return
	if admin && !slices.ContainsFunc(target.Units, func(u commerce.ReturnUnit) bool { return u.ReceivedAt != nil }) {
		actions = append(actions, "assign")
	}
	if r.Status != "approved" {
		return actions
	}
	if admin && target.Destination == "cherriva" || seller && target.Destination == "seller" {
		if slices.ContainsFunc(target.Units, func(u commerce.ReturnUnit) bool { return u.ReceivedAt == nil }) {
			actions = append(actions, "receive")
		}
		if slices.ContainsFunc(target.Units, func(u commerce.ReturnUnit) bool { return u.ReceivedAt != nil && u.Condition == "" }) {
			actions = append(actions, "inspect")
		}
	}
	if target.Destination == "cherriva" {
		if admin && slices.ContainsFunc(target.Units, func(u commerce.ReturnUnit) bool { return acceptedReturnUnit(u) && u.ForwardedAt == nil }) {
			actions = append(actions, "forward")
		}
		if (admin || seller) && slices.ContainsFunc(target.Units, func(u commerce.ReturnUnit) bool { return u.ForwardedAt != nil && u.ForwardReceivedAt == nil }) {
			actions = append(actions, "forward-receive")
		}
		if a.Surface == identity.SurfaceBackoffice && allowsAction(a, CommerceRefundsResolve) && slices.ContainsFunc(target.Units, returnUnitAvailable) {
			actions = append(actions, "refund")
		}
	}
	if slices.ContainsFunc(target.Units, returnUnitAvailable) {
		if admin {
			actions = append(actions, "replace")
		}
		if seller && target.Destination == "seller" {
			actions = append(actions, "seller-refund", "seller-replace")
		}
	}
	return actions
}

func returnItemView(w *Workspace, a identity.User, r commerce.OrderRequest, o orders.Order, item orders.Item, line commerce.OrderRequestItem) *ReturnItemView {
	v := &ReturnItemView{AllowedActions: returnItemActions(w, a, r, o, line), Units: []ReturnUnitView{}}
	if line.Return == nil {
		return v
	}
	details := line.Return
	v.Destination, v.ReturnTracking = details.Destination, details.ReturnTracking
	if a.Surface != identity.SurfaceCustomer {
		v.ReturnShippingPayer, v.ReplacementShippingPayer = details.ReturnShippingPayer, details.ReplacementShippingPayer
	}
	for i, u := range details.Units {
		view := ReturnUnitView{Number: i + 1, Received: u.ReceivedAt != nil, Condition: u.Condition, DispatchReference: u.DispatchReference}
		if a.Surface != identity.SurfaceCustomer {
			view.ForwardTracking, view.ForwardReceived = u.ForwardTracking, u.ForwardReceivedAt != nil
		}
		if u.RefundID != "" {
			for _, refund := range w.Commerce.OrderRefunds {
				if refund.ID == u.RefundID {
					view.RefundStatus = caseRefundSummary(w.Commerce, refund, false).Status
					break
				}
			}
		}
		if u.ReplacementID != "" {
			if replacement := findPurchase(w.Commerce, u.ReplacementID); replacement != nil {
				if a.Surface == identity.SurfaceSeller && replacement.Replacement != nil && replacement.Replacement.StoreID != o.StoreID {
					view.ReplacementStatus = "assigned"
					v.Units = append(v.Units, view)
					continue
				}
				view.ReplacementNumber = strconv.FormatInt(replacement.Number, 10)
				view.ReplacementStatus = replacement.FulfillmentState
				for _, order := range w.Orders {
					if slices.Contains(replacement.OrderIDs, order.ID) {
						view.DispatchReference = strings.Join(order.DispatchIdentifiers, "، ")
					}
				}
			}
		} else if u.DispatchReference != "" {
			view.ReplacementStatus = "shipped"
		}
		v.Units = append(v.Units, view)
	}
	if slices.Contains(v.AllowedActions, "replace") {
		v.Offers = returnReplacementOffers(*w, o, item)
	}
	if slices.Contains(v.AllowedActions, "refund") || slices.Contains(v.AllowedActions, "seller-refund") {
		if parent := findPurchase(w.Commerce, r.PurchaseID); parent != nil {
			count := 0
			for _, unit := range details.Units {
				if returnUnitAvailable(unit) {
					count++
				}
			}
			for n := 1; n <= count; n++ {
				f, _, err := selectedReturnRefund(w, parent, &r, &line, n)
				if err != nil {
					break
				}
				q := findQuote(w.Commerce, parent.QuoteID)
				if _, err = refundOriginalSources(w.Commerce, q, f.Amount, false); err != nil {
					break
				}
				_, bankErr := refundOriginalSources(w.Commerce, q, f.Amount, true)
				v.RefundPreviews = append(v.RefundPreviews, ReturnRefundPreview{Quantity: n, Amount: commerce.Toman(f.Amount), CanBank: bankErr == nil && f.Amount > 0})
			}
		}
	}
	return v
}

func validReturnPayer(name string) bool {
	return slices.Contains([]string{"cherriva", "seller", "customer"}, name)
}

func applyReturnIntake(w *Workspace, r *commerce.OrderRequest) error {
	for i := range r.Items {
		line := &r.Items[i]
		if line.Return == nil {
			continue
		}
		o, item, err := sourceOrderItem(w, line.OrderID, line.ItemID)
		if err != nil {
			return err
		}
		changed := false
		for j := range line.Return.Units {
			unit := &line.Return.Units[j]
			if !acceptedReturnUnit(*unit) {
				continue
			}
			if !unit.InventoryRecorded {
				if item.ReturnedQuantity >= item.Quantity-item.CancelledQuantity {
					return ErrConflict
				}
				item.ReturnedQuantity++
				unit.InventoryRecorded = true
				changed = true
			}
			if unit.Condition != "sellable" || unit.Restocked || line.Return.Destination == "cherriva" && unit.ForwardReceivedAt == nil {
				continue
			}
			for j := range w.Offers {
				offer := &w.Offers[j]
				if offer.ID == line.OfferID && offer.StoreID == o.StoreID {
					if offer.Stock >= MaxOfferStock {
						return ErrConflict
					}
					offer.Stock++
					offer.Version++
					unit.Restocked = true
					changed = true
					break
				}
			}
		}
		if changed {
			o.Version++
		}
	}
	return nil
}

func (s *Service) ProcessReturnItem(ctx context.Context, actor identity.User, in ReturnItemInput, key string) (json.RawMessage, error) {
	if in.Action == "refund" || strings.TrimSpace(in.Reason) == "" || !textBound(in.Reason, 1000) || !textBound(in.Reference, 150) {
		return nil, ErrInvalid
	}
	return s.mutateCommerce(ctx, "return-item:"+actor.ID, key, in, func(w Workspace) error {
		r := findOrderRequest(commerceState(&w), in.RequestID)
		if r == nil {
			return ErrNotFound
		}
		if _, err := caseReturnLine(r, in.OrderID, in.ItemID); err != nil {
			return err
		}
		o, p, err := liveOrder(&w, in.OrderID)
		if err != nil {
			return err
		}
		actor, err = orderAccess(w, actor, *o, *p)
		if err != nil {
			return err
		}
		if !canReviewOrderRequest(actor) && !(actor.Surface == identity.SurfaceSeller && canOrderOperate(w, actor, o.StoreID)) {
			return ErrForbidden
		}
		return nil
	}, func(w *Workspace, op string, now time.Time) (any, error) {
		c := commerceState(w)
		r := findOrderRequest(c, in.RequestID)
		if r == nil {
			return nil, ErrNotFound
		}
		line, err := caseReturnLine(r, in.OrderID, in.ItemID)
		if err != nil {
			return nil, err
		}
		o, item, err := sourceOrderItem(w, in.OrderID, in.ItemID)
		if err != nil {
			return nil, err
		}
		storeID := o.StoreID
		p := findPurchase(c, r.PurchaseID)
		if p == nil || p.Status != "confirmed" || !slices.Contains(p.OrderIDs, o.ID) || r.Version != in.Version {
			return nil, ErrConflict
		}
		actor, err = orderAccess(*w, actor, *o, *p)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(returnItemActions(w, actor, *r, *o, *line), in.Action) {
			return nil, ErrConflict
		}

		switch in.Action {
		case "assign":
			if (in.Destination != "cherriva" && in.Destination != "seller") ||
				!validReturnPayer(in.ReturnShippingPayer) || !validReturnPayer(in.ReplacementShippingPayer) {
				return nil, ErrInvalid
			}
			target := &commerce.ReturnLine{Destination: in.Destination, ReturnTracking: strings.TrimSpace(in.Reference),
				ReturnShippingPayer: in.ReturnShippingPayer, ReplacementShippingPayer: in.ReplacementShippingPayer}
			for _, index := range line.UnitIndices {
				target.Units = append(target.Units, commerce.ReturnUnit{Index: index})
			}
			line.Return = target
			if line.Reason == "" {
				line.Reason = strings.TrimSpace(in.Reason)
			}
		case "receive", "inspect", "forward", "forward-receive":
			if err = processPhysicalReturn(line, actor, in, now); err != nil {
				return nil, err
			}
			if err = applyReturnIntake(w, r); err != nil {
				return nil, err
			}
		case "seller-refund":
			if err = recordSellerReturnPayment(w, p, r, line, actor, in, op, now); err != nil {
				return nil, err
			}
		case "replace":
			if err = createReturnReplacement(w, p, r, line, *o, *item, in, now, op); err != nil {
				return nil, err
			}
			// Appending the replacement purchase may reallocate the purchases slice.
			p = findPurchase(c, r.PurchaseID)
		case "seller-replace":
			ref := strings.TrimSpace(in.Reference)
			if ref == "" {
				return nil, ErrInvalid
			}
			units, err := returnUnitSelection(line.Return, in.Quantity, returnUnitAvailable)
			if err != nil {
				return nil, err
			}
			for _, i := range units {
				line.Return.Units[i].DispatchReference = ref
				line.Return.Units[i].DispatchRecordedAt = &now
			}
		default:
			return nil, ErrInvalid
		}
		r.Version++
		p.Version++
		recordPurchaseEvent(p, actor, "return."+in.Action, now)
		event := &p.Events[len(p.Events)-1]
		event.ID, event.RequestID, event.OrderID = op, r.ID, in.OrderID
		commerceAudit(w, op, actor, "order.return."+in.Action, r.ID, strings.TrimSpace(in.Reason), now)
		audit := &w.Audit[len(w.Audit)-1]
		audit.StoreID = storeID
		audit.After = map[string]string{"order_id": in.OrderID, "item_id": in.ItemID, "quantity": strconv.Itoa(in.Quantity)}
		return orderRequestView(w, actor, *p, *r), nil
	})
}

func processPhysicalReturn(line *commerce.OrderRequestItem, actor identity.User, in ReturnItemInput, now time.Time) error {
	var eligible func(commerce.ReturnUnit) bool
	switch in.Action {
	case "receive":
		eligible = func(u commerce.ReturnUnit) bool { return u.ReceivedAt == nil }
	case "inspect":
		if !slices.Contains([]string{"sellable", "defective", "rejected"}, in.Condition) {
			return ErrInvalid
		}
		eligible = func(u commerce.ReturnUnit) bool { return u.ReceivedAt != nil && u.Condition == "" }
	case "forward":
		if strings.TrimSpace(in.Reference) == "" {
			return ErrInvalid
		}
		eligible = func(u commerce.ReturnUnit) bool { return acceptedReturnUnit(u) && u.ForwardedAt == nil }
	case "forward-receive":
		eligible = func(u commerce.ReturnUnit) bool { return u.ForwardedAt != nil && u.ForwardReceivedAt == nil }
	default:
		return ErrInvalid
	}
	units, err := returnUnitSelection(line.Return, in.Quantity, eligible)
	if err != nil {
		return err
	}
	for _, i := range units {
		unit := &line.Return.Units[i]
		switch in.Action {
		case "receive":
			unit.ReceivedAt, unit.ReceivedBy = &now, actor.ID
		case "inspect":
			unit.Condition, unit.InspectedAt, unit.InspectedBy = in.Condition, &now, actor.ID
		case "forward":
			unit.ForwardTracking, unit.ForwardedAt = strings.TrimSpace(in.Reference), &now
		case "forward-receive":
			unit.ForwardReceivedAt = &now
		}
	}
	return nil
}

func recordSellerReturnPayment(w *Workspace, p *commerce.Purchase, r *commerce.OrderRequest, line *commerce.OrderRequestItem, actor identity.User, in ReturnItemInput, op string, now time.Time) error {
	ref := strings.TrimSpace(in.Reference)
	date, err := time.Parse(time.DateOnly, in.PaidDate)
	if err != nil || ref == "" || !validDepositDate(in.PaidDate, now) {
		return ErrInvalid
	}
	f, units, err := selectedReturnRefund(w, p, r, line, in.Quantity)
	if err != nil {
		return err
	}
	amount, err := commerce.ParseToman(normalizeDigits(in.AmountToman))
	if err != nil || amount <= 0 || amount != f.Amount {
		return ErrConflict
	}
	q := findQuote(w.Commerce, p.QuoteID)
	f.OriginalSources, err = refundOriginalSources(w.Commerce, q, amount, true)
	if err != nil {
		return err
	}
	store := f.Adjustments[0].StoreID
	for _, prior := range w.Commerce.OrderRefunds {
		if prior.ExternalReference == ref && slices.ContainsFunc(prior.Adjustments, func(a commerce.RefundAdjustment) bool { return a.StoreID == store }) {
			return ErrConflict
		}
	}
	f.ID, f.Method, f.At, f.ActorID, f.Reason = op, "seller-bank", now, actor.ID, strings.TrimSpace(in.Reason)
	f.ExternalReference, f.ExternalPaidAt = ref, date
	w.Commerce.OrderRefunds = append(w.Commerce.OrderRefunds, f)
	for _, i := range units {
		line.Return.Units[i].RefundID = op
	}
	return nil
}
