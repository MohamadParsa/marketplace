package backoffice

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// ReturnFinanceRow is an operational adjustment to reconcile against the original
// sale. A seller-paid refund is evidence of an external movement, not a platform debit.
type ReturnFinanceRow struct {
	ID                    string    `json:"id"`
	PurchaseNumber        string    `json:"purchase_number"`
	RequestNumber         string    `json:"request_number"`
	StoreID               string    `json:"store_id"`
	StoreName             string    `json:"store_name"`
	Item                  string    `json:"item"`
	Quantity              int       `json:"quantity"`
	Kind                  string    `json:"kind"`
	Status                string    `json:"status"`
	SettlementStatus      string    `json:"settlement_status"`
	CustomerRefundToman   string    `json:"customer_refund_toman,omitempty"`
	PlatformDiscountToman string    `json:"platform_discount_toman,omitempty"`
	SellerDiscountToman   string    `json:"seller_discount_toman,omitempty"`
	CommissionBaseToman   string    `json:"commission_base_toman,omitempty"`
	SupplyCostToman       string    `json:"supply_cost_toman,omitempty"`
	ShippingPayer         string    `json:"shipping_payer,omitempty"`
	Reference             string    `json:"reference,omitempty"`
	ReplacementNumber     string    `json:"replacement_number,omitempty"`
	At                    time.Time `json:"at"`
}

type ReturnFinancePage struct {
	Items []ReturnFinanceRow `json:"items"`
	Total int                `json:"total"`
}

func (s *Service) ReadReturnFinance(ctx context.Context, a identity.User, number string, offset, limit int) (ReturnFinancePage, error) {
	out := ReturnFinancePage{Items: []ReturnFinanceRow{}}
	if offset < 0 || limit < 1 || limit > 100 || !textBound(number, 24) {
		return out, ErrInvalid
	}
	w, err := s.repository.Snapshot(ctx)
	if err != nil {
		return out, err
	}
	if err = requireCommerceAdmin(w, a, CommerceRefundsResolve); err != nil {
		return out, err
	}

	c := commerceState(&w)
	purchaseNumbers := map[string]string{}
	for _, p := range c.Purchases {
		purchaseNumbers[p.ID] = strconv.FormatInt(p.Number, 10)
	}
	requestNumbers := map[string]string{}
	for _, r := range c.OrderRequests {
		requestNumbers[r.ID] = strconv.FormatInt(r.Number, 10)
	}
	stores := map[string]string{}
	for _, store := range w.Stores {
		stores[store.ID] = store.Name
	}
	list := []ReturnFinanceRow{}
	number = normalizeDigits(strings.TrimSpace(number))
	for _, refund := range c.OrderRefunds {
		parent := purchaseNumbers[refund.PurchaseID]
		if number != "" && parent != number {
			continue
		}
		summary := caseRefundSummary(c, refund, true)
		ref := summary.ExternalReference
		if summary.Withdrawal != nil && summary.Status == "bank-completed" {
			ref = summary.Withdrawal.Reference
		}
		for i, line := range refund.Adjustments {
			if line.ItemID == "" && line.Kind != "packaging" {
				continue
			}
			itemName, quantity := "قلم سفارش", len(line.UnitIndices)
			if line.Kind == "packaging" {
				itemName, quantity = "هزینه بسته‌بندی و عملیات", 1
			} else if _, item, err := sourceOrderItem(&w, line.OrderID, line.ItemID); err == nil && item.Name != "" {
				itemName = item.Name
			}
			row := ReturnFinanceRow{ID: fmt.Sprintf("%s:%d", refund.ID, i), PurchaseNumber: parent, RequestNumber: requestNumbers[refund.RequestID],
				StoreID: line.StoreID, StoreName: stores[line.StoreID], Item: itemName, Quantity: quantity, Kind: refund.Method,
				Status: summary.Status, SettlementStatus: refund.SettlementStatus, CustomerRefundToman: commerce.Toman(line.Net),
				PlatformDiscountToman: commerce.Toman(line.DiscountPlatform), SellerDiscountToman: commerce.Toman(line.DiscountSeller),
				Reference: ref, At: summary.At, ShippingPayer: line.ReturnShippingPayer}
			if line.CommissionBase != nil {
				row.CommissionBaseToman = commerce.Toman(*line.CommissionBase)
			}
			list = append(list, row)
		}
	}
	for _, request := range c.OrderRequests {
		parent := purchaseNumbers[request.PurchaseID]
		if number != "" && parent != number {
			continue
		}
		for _, line := range request.Items {
			if line.Return == nil {
				continue
			}
			order, item, err := sourceOrderItem(&w, line.OrderID, line.ItemID)
			if err != nil {
				continue
			}
			for _, unit := range line.Return.Units {
				if unit.DispatchRecordedAt == nil || unit.DispatchReference == "" {
					continue
				}
				list = append(list, ReturnFinanceRow{ID: fmt.Sprintf("%s:%s:%d", request.ID, line.ItemID, unit.Index),
					PurchaseNumber: parent, RequestNumber: requestNumbers[request.ID], StoreID: order.StoreID, StoreName: stores[order.StoreID],
					Item: item.Name, Quantity: 1, Kind: "seller-replacement", Status: "shipped", SettlementStatus: "review-required",
					ShippingPayer: line.Return.ReplacementShippingPayer, Reference: unit.DispatchReference, At: *unit.DispatchRecordedAt})
			}
		}
	}
	for _, p := range c.Purchases {
		if p.Replacement == nil {
			continue
		}
		link := p.Replacement
		parent := purchaseNumbers[link.PurchaseID]
		if number != "" && parent != number {
			continue
		}
		row := ReturnFinanceRow{ID: p.ID, PurchaseNumber: parent, RequestNumber: requestNumbers[link.RequestID],
			StoreID: link.StoreID, StoreName: stores[link.StoreID], Quantity: len(link.UnitIndices), Kind: "replacement",
			Status: p.FulfillmentState, SettlementStatus: "review-required", ReplacementNumber: purchaseNumbers[p.ID],
			ShippingPayer: link.ShippingPayer, At: p.CreatedAt}
		if p.Status == "cancelled" {
			row.Status, row.SettlementStatus = "cancelled", "cancelled"
		}
		if _, item, err := sourceOrderItem(&w, link.OrderID, link.ItemID); err == nil {
			row.Item = item.Name
		}
		if link.SupplyCost != nil {
			row.SupplyCostToman = commerce.Toman(*link.SupplyCost)
		}
		list = append(list, row)
	}
	slices.SortFunc(list, func(a, b ReturnFinanceRow) int {
		if a.At.Equal(b.At) {
			return strings.Compare(a.ID, b.ID)
		}
		return b.At.Compare(a.At)
	})
	out.Total = len(list)
	start := min(offset, out.Total)
	out.Items = append(out.Items, list[start:min(out.Total, start+limit)]...)
	return out, nil
}
