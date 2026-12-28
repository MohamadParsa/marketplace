package backoffice

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceReportQuery struct {
	SettlementOverview bool

	OrderID      string
	Reference    string
	Kind         string
	From         *time.Time
	To           *time.Time
	StoreID      string
	CategoryID   string
	GatewayID    string
	SubGatewayID string
	Status       string
	Currency     string
}

type FinanceReportFilter struct {
	From         *time.Time `json:"from,omitempty"`
	To           *time.Time `json:"to,omitempty"`
	StoreID      string     `json:"store_id,omitempty"`
	CategoryID   string     `json:"category_id,omitempty"`
	GatewayID    string     `json:"gateway_id,omitempty"`
	SubGatewayID string     `json:"sub_gateway_id,omitempty"`
	Status       string     `json:"status,omitempty"`
	Currency     string     `json:"currency,omitempty"`
}

type FinanceReportTotal struct {
	Currency string   `json:"currency"`
	Amount   int64    `json:"amount"`
	Count    int      `json:"count"`
	TraceIDs []string `json:"trace_ids"`
}

type FinanceTraceRow struct {
	HasReceipt           bool                          `json:"has_receipt,omitempty"`
	CommissionComponents []finance.CommissionComponent `json:"commission_components,omitempty"`
	Reference            string                        `json:"reference,omitempty"`
	Direction            string                        `json:"direction,omitempty"`
	ExpectedAt           *time.Time                    `json:"expected_at,omitempty"`
	Allocations          []FinanceReportAllocation     `json:"allocations,omitempty"`
	ID                   string                        `json:"id"`
	Kind                 string                        `json:"kind"`
	SourceType           string                        `json:"source_type"`
	SourceID             string                        `json:"source_id"`
	OrderID              string                        `json:"order_id,omitempty"`
	OrderNumber          string                        `json:"order_number,omitempty"`
	PurchaseID           string                        `json:"purchase_id,omitempty"`
	ItemID               string                        `json:"item_id,omitempty"`
	StoreID              string                        `json:"store_id,omitempty"`
	StoreName            string                        `json:"store_name,omitempty"`
	CategoryID           string                        `json:"category_id,omitempty"`
	PartyID              string                        `json:"party_id,omitempty"`
	FromAccountID        string                        `json:"from_account_id,omitempty"`
	ToAccountID          string                        `json:"to_account_id,omitempty"`
	GatewayID            string                        `json:"gateway_id,omitempty"`
	GatewayName          string                        `json:"gateway_name,omitempty"`
	SubGatewayName       string                        `json:"sub_gateway_name,omitempty"`
	SubGatewayID         string                        `json:"sub_gateway_id,omitempty"`
	Currency             string                        `json:"currency"`
	Amount               int64                         `json:"amount"`
	GrossAmount          int64                         `json:"gross_amount,omitempty"`
	NetAmount            int64                         `json:"net_amount,omitempty"`
	Status               string                        `json:"status"`
	OccurredAt           time.Time                     `json:"occurred_at"`
	RelatedSourceID      string                        `json:"related_source_id,omitempty"`
}

type FinanceReportBalance struct {
	AccountID string `json:"account_id"`
	PartyID   string `json:"party_id,omitempty"`
	Currency  string `json:"currency"`
	Balance   int64  `json:"balance"`
}

type FinanceReportSummary struct {
	Operations          []FinanceReportTotal `json:"operations"`
	Receivables         []FinanceReportTotal `json:"receivables"`
	Reconciliation      []FinanceReportTotal `json:"reconciliation"`
	Statements          []FinanceReportTotal `json:"statements"`
	Book                []FinanceReportTotal `json:"book"`
	SellerCommissions   []FinanceReportTotal `json:"seller_commissions"`
	InternalCommissions []FinanceReportTotal `json:"internal_commissions"`
	Settlements         []FinanceReportTotal `json:"settlements"`
}

type FinanceReportAllocation struct {
	OrderID     string `json:"order_id"`
	OrderNumber string `json:"order_number,omitempty"`
	ItemID      string `json:"item_id,omitempty"`
	Amount      int64  `json:"amount"`
	Offset      int64  `json:"offset,omitempty"`
}

type FinanceReportView struct {
	StoreBalances     []FinanceStoreTotals   `json:"store_balances"`
	OrderBalances     []FinanceOrderBalance  `json:"order_balances"`
	LatestImportAt    *time.Time             `json:"latest_import_at,omitempty"`
	LatestStatementAt *time.Time             `json:"latest_statement_at,omitempty"`
	GeneratedAt       time.Time              `json:"generated_at"`
	TimeZone          string                 `json:"time_zone"`
	CurrencyUnit      string                 `json:"currency_unit"`
	Filters           FinanceReportFilter    `json:"filters"`
	Summary           FinanceReportSummary   `json:"summary"`
	Balances          []FinanceReportBalance `json:"balances"`
	Trace             []FinanceTraceRow      `json:"trace"`
}

func (s *Service) ReadFinanceReport(ctx context.Context, actor identity.User, query FinanceReportQuery) (FinanceReportView, error) {
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return FinanceReportView{}, err
	}
	query = normalizeFinanceReportQuery(query)
	seller := actor.Surface == identity.SurfaceSeller
	var allowedStores map[string]bool
	if seller {
		if _, e := catalogActor(state, actor); e != nil {
			return FinanceReportView{}, ErrForbidden
		}
		allowedStores = map[string]bool{}
		for _, storeID := range identity.MemberStoreIDs(state.StoreMemberships, actor.ID) {
			allowedStores[storeID] = true
		}
		if query.StoreID != "" && !allowedStores[query.StoreID] {
			return FinanceReportView{}, ErrForbidden
		}
	} else {
		current, e := currentActor(state, actor)
		if e != nil || !allowsAction(current, FinanceRead) {
			return FinanceReportView{}, ErrForbidden
		}
	}
	if query.StoreID != "" {
		allowedStores = map[string]bool{query.StoreID: true}
	}
	view := FinanceReportView{GeneratedAt: s.clock.Now(), TimeZone: "UTC", CurrencyUnit: "source currency", Filters: FinanceReportFilter{From: query.From, To: query.To, StoreID: query.StoreID, CategoryID: query.CategoryID, GatewayID: query.GatewayID, SubGatewayID: query.SubGatewayID, Status: query.Status, Currency: query.Currency}, Balances: []FinanceReportBalance{}, Trace: []FinanceTraceRow{}}
	if !seller && !query.SettlementOverview {
		balanceByAccount := map[string]int64{}
		for _, posting := range state.FinancePostings {
			if posting.Side == finance.PostingTo {
				balanceByAccount[posting.AccountID] += posting.Amount
			} else {
				balanceByAccount[posting.AccountID] -= posting.Amount
			}
		}
		for _, account := range state.FinanceAccounts {
			if query.Currency != "" && account.Currency != query.Currency {
				continue
			}
			view.Balances = append(view.Balances, FinanceReportBalance{AccountID: account.ID, PartyID: account.PartyID, Currency: account.Currency, Balance: balanceByAccount[account.ID]})
		}
	}
	storeNames := make(map[string]string, len(state.Stores))
	purchaseNumbers := financePurchaseNumbers(state)
	for _, order := range state.Orders {
		if order.StoreDisplayName != "" {
			storeNames[order.StoreID] = order.StoreDisplayName
		}
	}
	for _, store := range state.Stores {
		storeNames[store.ID] = store.Name
	}
	orderNumbers := make(map[string]string, len(state.Orders))
	for _, order := range state.Orders {
		orderNumbers[order.ID] = financeOrderNumber(state, order, purchaseNumbers)
	}
	gatewayNames := make(map[string]string)
	planNames := make(map[string]string)
	for _, gateway := range commerceState(&state).GatewaySettings {
		id := gateway.ID
		if id == "" {
			id = gateway.Provider
		}
		gatewayNames[id] = gateway.Name
		if gateway.Provider == digipayProvider {
			for _, plan := range digipayPlans {
				planNames[id+":"+plan.ID] = plan.Name
			}
		}
	}
	add := func(row FinanceTraceRow, bucket string) {
		row.StoreName = storeNames[row.StoreID]
		row.OrderNumber = orderNumbers[row.OrderID]
		if row.OrderNumber == "" {
			row.OrderNumber = purchaseNumbers[row.PurchaseID]
		}
		row.GatewayName = gatewayNames[row.GatewayID]
		row.SubGatewayName = planNames[row.GatewayID+":"+row.SubGatewayID]
		for i := range row.Allocations {
			row.Allocations[i].OrderNumber = orderNumbers[row.Allocations[i].OrderID]
		}
		if !financeReportRowMatches(row, query, allowedStores) {
			return
		}
		view.Trace = append(view.Trace, row)
		appendFinanceReportTotal(&view.Summary, bucket, row)
	}
	asOf := view.GeneratedAt.Add(time.Nanosecond)
	if query.To != nil && query.To.Before(asOf) {
		asOf = *query.To
	}
	orderIndex := newFinanceOrderIndex(state, asOf)
	view.OrderBalances = []FinanceOrderBalance{}
	for _, order := range state.Orders {
		if order.Status == "superseded" || allowedStores != nil && !allowedStores[order.StoreID] || query.OrderID != "" && order.ID != query.OrderID && orderNumbers[order.ID] != query.OrderID {
			continue
		}
		purchase := orderIndex.purchaseForOrder(order)
		placedAt := purchase.CreatedAt
		if placedAt.IsZero() && query.SettlementOverview {
			placedAt, _ = time.Parse(time.RFC3339, order.CreatedAt)
		}
		if !placedAt.IsZero() && !placedAt.Before(asOf) || placedAt.IsZero() && !query.SettlementOverview {
			continue
		}
		for _, item := range order.Items {
			row := buildFinanceOrderBalance(state, orderIndex, order, item, asOf)
			if row.OrderNumber == "" {
				row.OrderNumber = orderNumbers[order.ID]
			}
			view.OrderBalances = append(view.OrderBalances, row)
		}
	}
	view.StoreBalances = reportFinanceStoreBalances(state, view.OrderBalances, query.From, asOf)
	if query.SettlementOverview {
		if seller {
			reportedStores := map[string]bool{}
			for _, row := range view.StoreBalances {
				reportedStores[row.StoreID] = true
			}
			for _, store := range state.Stores {
				if allowedStores[store.ID] && !reportedStores[store.ID] {
					view.StoreBalances = append(view.StoreBalances, FinanceStoreTotals{StoreID: store.ID, StoreName: store.Name})
				}
			}
		}
		if query.StoreID != "" {
			addFinanceReportPayments(state, seller, allowedStores, add)
		} else {
			view.OrderBalances = nil
		}
		return view, nil
	}
	if seller {
		for _, row := range view.OrderBalances {
			purchase := orderIndex.purchases[row.purchaseID]
			if purchase.ConfirmedAt == nil || row.CustomerPaidForItem <= 0 {
				continue
			}
			add(FinanceTraceRow{ID: "seller-item-payment:" + row.ItemID, Kind: "seller_item_payment", Direction: "customer_payment",
				SourceID: purchase.ID, SourceType: "order_payment_snapshot", OrderID: row.OrderID, ItemID: row.ItemID, StoreID: row.StoreID,
				Currency: "IRR", Amount: row.CustomerPaidForItem, OccurredAt: *purchase.ConfirmedAt, Status: "accepted"}, "operations")
		}
	}
	for _, operation := range state.FinanceOperations {
		// A gateway payment is purchase-wide until its store shares are allocated.
		if seller && (operation.Status != finance.OperationAccepted || operation.EventType == finance.OperationPaymentSucceeded || operation.EventType == finance.OperationPaymentFailed) {
			continue
		}
		category := reportCategory(state, operation.StoreID, operation.ItemID)
		add(FinanceTraceRow{ID: "operation:" + operation.ID, Kind: operation.EventType, SourceType: "operation", SourceID: operation.ID, OrderID: operation.OrderID, PurchaseID: operation.PurchaseID, ItemID: operation.ItemID, StoreID: operation.StoreID, CategoryID: category, GatewayID: operation.GatewayID, SubGatewayID: operation.SubGatewayID, Currency: operation.Currency, Amount: operation.Amount, Status: operation.Status, OccurredAt: operation.OccurredAt}, "operations")
	}
	if !seller {
		for _, batch := range state.FinanceStatementBatches {
			if batch.Status != finance.StatementCancelled && (view.LatestImportAt == nil || batch.CreatedAt.After(*view.LatestImportAt)) {
				at := batch.CreatedAt
				view.LatestImportAt = &at
			}
		}
		for _, receivable := range state.FinanceReceivables {
			operation := findFinanceOperation(state, receivable.OperationID)
			storeID, category := "", ""
			if operation != nil {
				storeID, category = operation.StoreID, reportCategory(state, operation.StoreID, operation.ItemID)
			}
			add(FinanceTraceRow{ID: "receivable:" + receivable.ID, Kind: "receivable", ExpectedAt: receivable.ExpectedAt, SourceType: "gateway_receivable", SourceID: receivable.ID, OrderID: receivable.OrderID, PurchaseID: receivable.PurchaseID, StoreID: storeID, CategoryID: category, GatewayID: receivable.GatewayID, SubGatewayID: receivable.SubGatewayID, Currency: receivable.Currency, Amount: receivable.NetAmount, GrossAmount: receivable.GrossAmount, NetAmount: receivable.NetAmount, Status: receivable.Status, OccurredAt: receivable.EffectiveAt, RelatedSourceID: receivable.OperationID}, "receivables")
		}
		for _, row := range state.FinanceStatementRows {
			if row.SourceType == finance.StatementProviderTransaction {
				continue
			}
			if row.Status != finance.StatementCancelled && (view.LatestStatementAt == nil || row.EffectiveAt.After(*view.LatestStatementAt)) {
				at := row.EffectiveAt
				view.LatestStatementAt = &at
			}
			add(FinanceTraceRow{ID: "statement-row:" + row.ID, Kind: "statement", Direction: row.Direction, Reference: row.Reference, SourceType: "statement_row", SourceID: row.ID, GatewayID: row.GatewayID, SubGatewayID: row.SubGatewayID, Currency: row.Currency, Amount: row.Amount, Status: row.Status, OccurredAt: row.EffectiveAt, RelatedSourceID: row.BatchID}, "statements")
		}
		for _, entry := range state.FinanceBookEntries {
			add(FinanceTraceRow{ID: "book-entry:" + entry.ID, Kind: "book_entry", SourceType: "book_entry", SourceID: entry.ID, PartyID: entry.PartyID, FromAccountID: entry.FromAccountID, ToAccountID: entry.ToAccountID, Currency: entry.Currency, Amount: entry.Amount, Status: entry.Status, OccurredAt: entry.EffectiveAt}, "book")
		}
	}
	for _, row := range reportGatewayReceipts(state, seller) {
		add(row, "reconciliation")
	}
	for _, calculation := range state.FinanceCommissionCalculations {
		add(FinanceTraceRow{ID: "seller-commission:" + calculation.ID, Kind: "seller_commission", CommissionComponents: calculation.Components, SourceType: "commission_calculation", SourceID: calculation.ID, OrderID: calculation.OrderID, PurchaseID: calculation.PurchaseID, ItemID: calculation.ItemID, StoreID: calculation.StoreID, CategoryID: calculation.CategoryID, Currency: calculation.Currency, Amount: calculation.CommissionAmount, GrossAmount: calculation.BaseAmount, NetAmount: calculation.CommissionAmount, Status: calculation.Status, OccurredAt: calculation.OccurredAt, RelatedSourceID: calculation.EventID}, "seller_commissions")
	}
	if !seller {
		for _, calculation := range state.FinanceInternalCommissionCalculations {
			add(FinanceTraceRow{ID: "internal-commission:" + calculation.ID, Kind: "internal_commission", SourceType: "internal_commission_calculation", SourceID: calculation.ID, OrderID: calculation.OrderID, PurchaseID: calculation.PurchaseID, ItemID: calculation.ItemID, StoreID: calculation.StoreID, CategoryID: calculation.CategoryID, Currency: calculation.Currency, Amount: calculation.CommissionAmount, GrossAmount: calculation.BaseAmount, NetAmount: calculation.CommissionAmount, Status: calculation.Status, OccurredAt: calculation.OccurredAt, RelatedSourceID: calculation.EventID}, "internal_commissions")
		}
	}
	for _, document := range state.FinanceSettlementDocuments {
		if seller && (!sellerSettlementKind(document.Kind) || !allowedStores[document.PartyID]) {
			continue
		}
		storeID, category := settlementStoreCategory(state, document)
		if storeID == "" && sellerSettlementKind(document.Kind) {
			storeID = document.PartyID
		}
		add(FinanceTraceRow{ID: "settlement:" + document.ID, Kind: document.Kind, SourceType: "settlement_document", SourceID: document.ID, StoreID: storeID, CategoryID: category, Currency: document.Currency, Amount: document.PaidAmount, GrossAmount: document.TotalAmount, NetAmount: document.RemainingAmount, Status: document.Status, OccurredAt: document.CreatedAt}, "settlements")
	}
	for _, refund := range orderIndex.commerce.OrderRefunds {
		reference := ""
		if !seller && refund.Method == "online" {
			reference = refund.ExternalReference
		}
		for i, adjustment := range refund.Adjustments {
			if adjustment.OrderID == "" || adjustment.StoreID == "" {
				continue
			}
			rowID := fmt.Sprintf("refund:%s:%d", refund.ID, i)
			add(FinanceTraceRow{ID: rowID, Kind: "refund.created", Direction: "out", SourceType: "refund_adjustment", SourceID: refund.ID, OrderID: adjustment.OrderID, ItemID: adjustment.ItemID,
				StoreID: adjustment.StoreID, PurchaseID: refund.PurchaseID, Reference: reference, Currency: "IRR", Amount: int64(adjustment.Net), OccurredAt: refund.At}, "operations")
		}
	}
	addFinanceReportPayments(state, seller, allowedStores, add)
	return view, nil
}

func addFinanceReportPayments(state Workspace, seller bool, allowedStores map[string]bool, add func(FinanceTraceRow, string)) {
	for _, payment := range state.FinanceSettlementPayments {
		storeID, category := "", ""
		document := findFinanceSettlement(state, payment.SettlementID)
		if seller && (document == nil || !sellerSettlementKind(document.Kind) || !allowedStores[document.PartyID]) {
			continue
		}
		if document != nil {
			storeID, category = settlementStoreCategory(state, *document)
			if storeID == "" && sellerSettlementKind(document.Kind) {
				storeID = document.PartyID
			}
		}
		row := FinanceTraceRow{ID: "settlement-payment:" + payment.ID, Kind: "settlement_payment", SourceType: "settlement_payment", SourceID: payment.ID, StoreID: storeID, CategoryID: category,
			Currency: payment.Currency, Amount: payment.Amount, Status: payment.Status, OccurredAt: settlementPaymentDate(payment), RelatedSourceID: payment.SettlementID, Reference: payment.ExternalReference, HasReceipt: payment.ReceiptHash != ""}
		if document != nil {
			row.Direction = document.Kind
			if payment.ExternalAmount == 0 && payment.OffsetAmount > 0 {
				row.Direction = "offset"
			}
			row.Allocations = financePaymentReportAllocations(state, *document, payment)
		}
		add(row, "settlements")
	}
}

func sellerSettlementKind(kind string) bool {
	return sellerBalanceSettlement(kind) || kind == finance.SettlementKindSellerCommission
}

func financeReportRowMatches(row FinanceTraceRow, query FinanceReportQuery, allowedStores map[string]bool) bool {
	if allowedStores != nil && !allowedStores[row.StoreID] {
		// Store-scoped roles only see rows linked to one of their stores.
		return false
	}
	if query.Kind != "" && row.Kind != query.Kind || query.Reference != "" && !strings.Contains(strings.ToLower(row.Reference+" "+row.SourceID+" "+row.RelatedSourceID), strings.ToLower(query.Reference)) {
		return false
	}
	if query.OrderID != "" && row.OrderID != query.OrderID && row.OrderNumber != query.OrderID {
		found := false
		for _, allocation := range row.Allocations {
			found = found || allocation.OrderID == query.OrderID || allocation.OrderNumber == query.OrderID
		}
		if !found {
			return false
		}
	}
	if query.StoreID != "" && row.StoreID != query.StoreID || query.CategoryID != "" && row.CategoryID != query.CategoryID || query.GatewayID != "" && row.GatewayID != query.GatewayID || query.SubGatewayID != "" && row.SubGatewayID != query.SubGatewayID || query.Status != "" && row.Status != query.Status || query.Currency != "" && row.Currency != query.Currency {
		return false
	}
	if query.From != nil && row.OccurredAt.Before(*query.From) || query.To != nil && !row.OccurredAt.Before(*query.To) {
		return false
	}
	return true
}

func appendFinanceReportTotal(summary *FinanceReportSummary, bucket string, row FinanceTraceRow) {
	var totals *[]FinanceReportTotal
	switch bucket {
	case "operations":
		totals = &summary.Operations
	case "receivables":
		totals = &summary.Receivables
	case "reconciliation":
		totals = &summary.Reconciliation
	case "statements":
		totals = &summary.Statements
	case "book":
		totals = &summary.Book
	case "seller_commissions":
		totals = &summary.SellerCommissions
	case "internal_commissions":
		totals = &summary.InternalCommissions
	case "settlements":
		totals = &summary.Settlements
	}
	for i := range *totals {
		if (*totals)[i].Currency == row.Currency {
			(*totals)[i].Amount += row.Amount
			(*totals)[i].Count++
			(*totals)[i].TraceIDs = append((*totals)[i].TraceIDs, row.ID)
			return
		}
	}
	*totals = append(*totals, FinanceReportTotal{Currency: row.Currency, Amount: row.Amount, Count: 1, TraceIDs: []string{row.ID}})
}

func findFinanceOperation(state Workspace, id string) *finance.Operation {
	for i := range state.FinanceOperations {
		if state.FinanceOperations[i].ID == id {
			return &state.FinanceOperations[i]
		}
	}
	return nil
}

func findFinanceReceivable(state Workspace, id string) *finance.GatewayReceivable {
	for i := range state.FinanceReceivables {
		if state.FinanceReceivables[i].ID == id {
			return &state.FinanceReceivables[i]
		}
	}
	return nil
}

func findFinanceSettlement(state Workspace, id string) *finance.SettlementDocument {
	for i := range state.FinanceSettlementDocuments {
		if state.FinanceSettlementDocuments[i].ID == id {
			return &state.FinanceSettlementDocuments[i]
		}
	}
	return nil
}

func reportCategory(state Workspace, storeID, itemID string) string {
	for _, order := range state.Orders {
		if order.StoreID != storeID {
			continue
		}
		for _, item := range order.Items {
			if item.ID != itemID {
				continue
			}
			for _, product := range state.Products {
				if product.ID == item.ProductID {
					return product.CategoryID
				}
			}
		}
	}
	return ""
}

func settlementStoreCategory(state Workspace, document finance.SettlementDocument) (string, string) {
	for _, line := range document.Lines {
		if line.SourceType == finance.SettlementSourceSellerCommission {
			for _, item := range state.FinanceCommissionCalculations {
				if item.ID == line.SourceID {
					return item.StoreID, item.CategoryID
				}
			}
		}
		if line.SourceType == finance.SettlementSourceInternalCommission {
			for _, item := range state.FinanceInternalCommissionCalculations {
				if item.ID == line.SourceID {
					return item.StoreID, item.CategoryID
				}
			}
		}
		if line.SourceType == finance.SettlementSourceSellerItem || line.SourceType == finance.SettlementSourceSellerRecovery {
			for _, order := range state.Orders {
				for _, item := range order.Items {
					if item.ID == line.SourceID {
						return order.StoreID, reportCategory(state, order.StoreID, item.ID)
					}
				}
			}
		}
	}
	return "", ""
}

func normalizeFinanceReportQuery(query FinanceReportQuery) FinanceReportQuery {
	query.StoreID, query.CategoryID, query.GatewayID, query.SubGatewayID, query.Status, query.Currency = strings.TrimSpace(query.StoreID), strings.TrimSpace(query.CategoryID), strings.TrimSpace(query.GatewayID), strings.TrimSpace(query.SubGatewayID), strings.TrimSpace(query.Status), strings.TrimSpace(query.Currency)
	return query
}
