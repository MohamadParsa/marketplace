package backoffice

import (
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
)

func reportGatewayReceipts(state Workspace, seller bool) []FinanceTraceRow {
	storeByOrder := map[string]string{}
	for _, order := range state.Orders {
		storeByOrder[order.ID] = order.StoreID
	}
	statements := map[string]finance.StatementRow{}
	for _, row := range state.FinanceStatementRows {
		statements[row.ID] = row
	}
	receivables := map[string]finance.GatewayReceivable{}
	for _, item := range state.FinanceReceivables {
		receivables[item.ID] = item
	}
	rows := []FinanceTraceRow{}
	for _, allocation := range state.FinanceReconciliationAllocations {
		bank := statements[allocation.StatementRowID]
		occurred := bank.EffectiveAt
		if occurred.IsZero() {
			occurred = allocation.CreatedAt
		}
		receivable := receivables[allocation.ReceivableID]
		row := FinanceTraceRow{ID: "reconciliation:" + allocation.ID, Kind: "reconciliation", Direction: "gateway_receipt",
			SourceType: "reconciliation_allocation", SourceID: allocation.ID, GatewayID: receivable.GatewayID,
			SubGatewayID: receivable.SubGatewayID, Currency: allocation.Currency, Amount: allocation.Amount,
			Status: "allocated", OccurredAt: occurred, ExpectedAt: receivable.ExpectedAt, RelatedSourceID: allocation.ReceivableID,
			Reference: bank.Reference}
		for _, share := range allocation.OrderShares {
			if seller {
				scoped := row
				scoped.ID += ":" + share.OrderID
				scoped.Amount, scoped.OrderID, scoped.StoreID = share.Amount, share.OrderID, storeByOrder[share.OrderID]
				if scoped.StoreID != "" {
					rows = append(rows, receiptTraceWithCorrection(scoped, allocation)...)
				}
			} else {
				row.Allocations = append(row.Allocations, FinanceReportAllocation{OrderID: share.OrderID, Amount: share.Amount})
			}
		}
		if !seller {
			if len(row.Allocations) == 1 {
				row.OrderID = row.Allocations[0].OrderID
				row.StoreID = storeByOrder[row.OrderID]
			}
			rows = append(rows, receiptTraceWithCorrection(row, allocation)...)
		}
	}
	return rows
}

func receiptTraceWithCorrection(row FinanceTraceRow, allocation finance.ReconciliationAllocation) []FinanceTraceRow {
	if allocation.CancelledAt == nil {
		return []FinanceTraceRow{row}
	}
	correction := row
	correction.ID += ":cancel"
	correction.Status, correction.Amount, correction.OccurredAt = "cancelled", -row.Amount, *allocation.CancelledAt
	correction.Allocations = make([]FinanceReportAllocation, len(row.Allocations))
	copy(correction.Allocations, row.Allocations)
	for index := range correction.Allocations {
		correction.Allocations[index].Amount *= -1
	}
	return []FinanceTraceRow{row, correction}
}
