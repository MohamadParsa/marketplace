package backoffice

import (
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

func financePurchaseNumbers(state Workspace) map[string]string {
	numbers := make(map[string]string)
	if state.Commerce != nil {
		for _, purchase := range state.Commerce.Purchases {
			if purchase.Number > 0 {
				numbers[purchase.ID] = strconv.FormatInt(purchase.Number, 10)
			}
		}
	}
	return numbers
}

func financeOrderNumber(state Workspace, order orders.Order, purchases map[string]string) string {
	switch {
	case order.PurchaseNumber != "":
		return order.PurchaseNumber
	case purchases[order.PurchaseID] != "":
		return purchases[order.PurchaseID]
	case state.RecordNumbers["order|"+order.ID] > 0:
		return strconv.FormatInt(state.RecordNumbers["order|"+order.ID], 10)
	default:
		return ""
	}
}

type FinanceSettlementSourceLabel struct {
	OrderID     string `json:"order_id,omitempty"`
	OrderNumber string `json:"order_number,omitempty"`
	ItemName    string `json:"item_name,omitempty"`
}

func financeSettlementLabels(state Workspace) (map[string]FinanceSettlementSourceLabel, map[string]string) {
	items := make(map[string]FinanceSettlementSourceLabel)
	parties := make(map[string]string)
	purchases := financePurchaseNumbers(state)
	for _, order := range state.Orders {
		if order.StoreDisplayName != "" {
			parties["store:"+order.StoreID] = order.StoreDisplayName
		}
		number := financeOrderNumber(state, order, purchases)
		for _, item := range order.Items {
			items[item.ID] = FinanceSettlementSourceLabel{OrderID: order.ID, OrderNumber: number, ItemName: item.Name}
		}
	}
	for _, store := range state.Stores {
		parties["store:"+store.ID] = store.Name
	}
	for _, user := range state.Users {
		parties["person:"+user.ID] = user.Name
	}
	sources := make(map[string]FinanceSettlementSourceLabel)
	for id, item := range items {
		sources[finance.SettlementSourceSellerItem+":"+id] = item
		sources[finance.SettlementSourceSellerRecovery+":"+id] = item
	}
	for _, record := range state.FinanceCommissionCalculations {
		sources[finance.SettlementSourceSellerCommission+":"+record.ID] = items[record.ItemID]
	}
	for _, record := range state.FinanceInternalCommissionCalculations {
		sources[finance.SettlementSourceInternalCommission+":"+record.ID] = items[record.ItemID]
	}
	for _, record := range state.FinanceCommissionAdjustments {
		sources[finance.SettlementSourceSellerAdjustment+":"+record.ID] = items[record.ItemID]
	}
	for _, record := range state.FinanceInternalCommissionAdjustments {
		sources[finance.SettlementSourceInternalAdjustment+":"+record.ID] = items[record.ItemID]
	}
	return sources, parties
}
