package backoffice

import (
	"slices"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
)

func financePaymentReportAllocations(state Workspace, document finance.SettlementDocument, payment finance.SettlementPayment) []FinanceReportAllocation {
	ordersByItem := map[string]string{}
	for _, order := range state.Orders {
		if order.StoreID != document.PartyID {
			continue
		}
		for _, item := range order.Items {
			ordersByItem[item.ID] = order.ID
		}
	}
	for _, item := range state.FinanceCommissionCalculations {
		if item.StoreID == document.PartyID {
			ordersByItem[item.ID] = item.OrderID
		}
	}
	for _, item := range state.FinanceCommissionAdjustments {
		ordersByItem[item.ID] = ordersByItem[item.CalculationID]
	}
	lines := map[string]string{}
	for _, line := range document.Lines {
		lines[line.ID] = line.SourceID
	}
	rows := []FinanceReportAllocation{}
	for _, item := range payment.Allocations {
		if source := lines[item.LineID]; ordersByItem[source] != "" {
			rows = append(rows, FinanceReportAllocation{OrderID: ordersByItem[source], ItemID: source, Amount: item.ExternalAmount, Offset: item.OffsetAmount})
		}
	}
	return rows
}

type FinanceStoreTotals struct {
	Available          int64      `json:"available"`
	Ready              int64      `json:"ready"`
	Unscheduled        int64      `json:"unscheduled"`
	StoreID            string     `json:"store_id"`
	StoreName          string     `json:"store_name,omitempty"`
	OpeningPayable     int64      `json:"opening_payable"`
	OpeningRecoverable int64      `json:"opening_recoverable"`
	ClosingPayable     int64      `json:"closing_payable"`
	ClosingRecoverable int64      `json:"closing_recoverable"`
	Overdue            int64      `json:"overdue"`
	NextAt             *time.Time `json:"next_at,omitempty"`
}

func reportFinanceStoreBalances(state Workspace, balances []FinanceOrderBalance, from *time.Time, asOf time.Time) []FinanceStoreTotals {
	totals := map[string]FinanceStoreTotals{}
	items := map[string]bool{}
	for _, row := range balances {
		current := totals[row.StoreID]
		current.StoreID, current.StoreName = row.StoreID, row.StoreName
		current.ClosingPayable += row.Remaining
		current.Available += row.Available
		current.ClosingRecoverable += row.Overpaid
		if row.DueAt == nil {
			current.Unscheduled += row.Remaining
		} else if !row.DueAt.After(asOf) {
			current.Ready += row.Available
		}
		if row.Status == "overdue" {
			current.Overdue += row.Remaining
		}
		if row.Remaining > 0 && row.DueAt != nil && !row.DueAt.Before(asOf) && (current.NextAt == nil || row.DueAt.Before(*current.NextAt)) {
			current.NextAt = row.DueAt
		}
		totals[row.StoreID] = current
		items[row.ItemID] = true
	}
	if from != nil && len(totals) > 0 {
		opening := newFinanceOrderIndex(state, *from)
		for _, order := range state.Orders {
			current, ok := totals[order.StoreID]
			if !ok {
				continue
			}
			for _, item := range order.Items {
				if items[item.ID] {
					row := buildFinanceOrderBalance(state, opening, order, item, *from)
					current.OpeningPayable += row.Remaining
					current.OpeningRecoverable += row.Overpaid
				}
			}
			totals[order.StoreID] = current
		}
	}
	result := make([]FinanceStoreTotals, 0, len(totals))
	for _, row := range totals {
		result = append(result, row)
	}
	slices.SortFunc(result, func(a, b FinanceStoreTotals) int {
		if a.StoreID < b.StoreID {
			return -1
		}
		if a.StoreID > b.StoreID {
			return 1
		}
		return 0
	})
	return result
}
