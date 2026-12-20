package backoffice

import (
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
)

func receiptOrderOptions(state Workspace, receivable finance.GatewayReceivable) []FinanceDirectoryOption {
	list := []FinanceDirectoryOption{}
	for _, order := range state.Orders {
		if receivable.PurchaseID != "" && order.PurchaseID == receivable.PurchaseID || receivable.PurchaseID == "" && order.ID == receivable.OrderID {
			name := order.PurchaseNumber
			if name == "" {
				name = order.ID
			}
			if order.StoreDisplayName != "" {
				name += " · " + order.StoreDisplayName
			}
			list = append(list, FinanceDirectoryOption{ID: order.ID, Name: name})
		}
	}
	return list
}

func validateReceiptOrderShares(state Workspace, receivable finance.GatewayReceivable, input FinanceAllocationInput) ([]finance.ReceiptOrderShare, error) {
	shares := input.OrderShares
	options := receiptOrderOptions(state, receivable)
	if len(shares) == 0 && len(options) == 1 {
		shares = []finance.ReceiptOrderShare{{OrderID: options[0].ID, Amount: input.Amount}}
	}
	if len(shares) > 100 {
		return nil, ErrInvalid
	}
	bounds := map[string]int64{}
	for _, order := range state.Orders {
		if receivable.PurchaseID != "" && order.PurchaseID == receivable.PurchaseID || receivable.PurchaseID == "" && order.ID == receivable.OrderID {
			bounds[order.ID] = order.Total() + order.ShippingFee + order.PackagingFee
		}
	}
	// Prior receipts across all attempts on the same purchase count toward the order ceiling.
	for _, allocation := range state.FinanceReconciliationAllocations {
		if allocation.CancelledAt != nil {
			continue
		}
		for _, paid := range allocation.OrderShares {
			if _, ok := bounds[paid.OrderID]; ok {
				bounds[paid.OrderID] -= paid.Amount
			}
		}
	}
	remaining := input.Amount
	seen := map[string]bool{}
	for _, share := range shares {
		if seen[share.OrderID] || share.Amount <= 0 || share.Amount > remaining || share.Amount > bounds[share.OrderID] {
			return nil, ErrInvalid
		}
		seen[share.OrderID] = true
		remaining -= share.Amount
	}
	return shares, nil
}
