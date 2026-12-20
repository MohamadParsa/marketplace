package backoffice

import (
	"context"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type FinanceDashboard struct {
	GeneratedAt              time.Time             `json:"generated_at"`
	From                     time.Time             `json:"from"`
	To                       time.Time             `json:"to"`
	Orders                   int                   `json:"orders"`
	Sales                    int64                 `json:"sales"`
	Refunds                  int64                 `json:"refunds"`
	NetSales                 int64                 `json:"net_sales"`
	DeliveryCollections      int64                 `json:"delivery_collections"`
	MarketplaceDiscounts     int64                 `json:"marketplace_discounts"`
	SellerShare              int64                 `json:"seller_share"`
	SellerCommission         int64                 `json:"seller_commission"`
	SellerRefundPayments     int64                 `json:"seller_refund_payments"`
	OtherIncome              int64                 `json:"other_income"`
	SiteIncome               int64                 `json:"site_income"`
	GatewayReportedFee       int64                 `json:"gateway_reported_fee"`
	GatewayEstimatedFee      int64                 `json:"gateway_estimated_fee"`
	FinancingFee             int64                 `json:"financing_fee"`
	GatewayOtherDeduction    int64                 `json:"gateway_other_deduction"`
	InternalCommission       int64                 `json:"internal_commission"`
	ReplacementCost          int64                 `json:"replacement_cost"`
	FulfillmentExpense       int64                 `json:"fulfillment_expense"`
	OperatingExpense         int64                 `json:"operating_expense"`
	TaxExpense               int64                 `json:"tax_expense"`
	Deductions               int64                 `json:"deductions"`
	OperatingProfit          int64                 `json:"operating_profit"`
	IncompleteOrders         int                   `json:"incomplete_orders"`
	UnpricedGatewayPayments  int                   `json:"unpriced_gateway_payments"`
	EstimatedGatewayPayments int                   `json:"estimated_gateway_payments"`
	CommissionExceptions     int                   `json:"commission_exceptions"`
	UnclassifiedBookEntries  int                   `json:"unclassified_book_entries"`
	ClassifiedBookEntries    int                   `json:"classified_book_entries"`
	Days                     []FinanceDashboardDay `json:"days"`
}

type FinanceDashboardDay struct {
	Date     string `json:"date"`
	Orders   int    `json:"orders"`
	NetSales int64  `json:"net_sales"`
}

func (s *Service) ReadFinanceDashboard(ctx context.Context, actor identity.User, from, to *time.Time) (FinanceDashboard, error) {
	if actor.Surface != identity.SurfaceBackoffice || actor.Role != identity.RoleSuperAdmin {
		return FinanceDashboard{}, ErrForbidden
	}
	state, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return FinanceDashboard{}, err
	}
	current, err := currentActor(state, actor)
	if err != nil || current.Role != identity.RoleSuperAdmin {
		return FinanceDashboard{}, ErrForbidden
	}
	now := s.clock.Now()
	today := now.In(financeDashboardZone)
	end := time.Date(today.Year(), today.Month(), today.Day()+1, 0, 0, 0, 0, financeDashboardZone)
	if to != nil {
		end = *to
	}
	start := end.AddDate(0, 0, -30)
	if from != nil {
		start = *from
	}
	if !start.Before(end) || end.Sub(start) > 366*24*time.Hour {
		return FinanceDashboard{}, ErrInvalid
	}
	return buildFinanceDashboard(state, now, start, end), nil
}

var financeDashboardZone = time.FixedZone("Asia/Tehran", 3*3600+30*60)

type financeDashboardOrder struct {
	quote        commerce.Quote
	sellerShare  int64
	net          *FinanceDashboardDay
	incomplete   bool
	matchedLines int
}

func buildFinanceDashboard(state Workspace, now, from, to time.Time) FinanceDashboard {
	view := FinanceDashboard{GeneratedAt: now, From: from, To: to, Days: []FinanceDashboardDay{}}
	inPeriod := func(at time.Time) bool {
		return !at.Before(from) && at.Before(to) && !at.After(now)
	}
	sales := map[string]*financeDashboardOrder{}
	days := map[string]*FinanceDashboardDay{}
	localFrom := from.In(financeDashboardZone)
	firstDay := time.Date(localFrom.Year(), localFrom.Month(), localFrom.Day(), 0, 0, 0, 0, financeDashboardZone)
	for at := firstDay; at.Before(to) && !at.After(now); at = at.AddDate(0, 0, 1) {
		key := at.Format(time.DateOnly)
		days[key] = &FinanceDashboardDay{Date: key}
	}
	commerceData := commerceState(&state)
	quotes := make(map[string]commerce.Quote, len(commerceData.Quotes))
	for _, quote := range commerceData.Quotes {
		quotes[quote.ID] = quote
	}
	for _, purchase := range commerceData.Purchases {
		if purchase.ConfirmedAt == nil || !inPeriod(*purchase.ConfirmedAt) {
			continue
		}
		if replacement := purchase.Replacement; replacement != nil {
			if purchase.CancelledAt == nil && replacement.SupplyCost != nil {
				view.ReplacementCost += int64(*replacement.SupplyCost)
			}
			continue
		}
		key := purchase.ConfirmedAt.In(financeDashboardZone).Format(time.DateOnly)
		day := days[key]
		quote, ok := quotes[purchase.QuoteID]
		sale := &financeDashboardOrder{quote: quote, net: day, incomplete: !ok}
		sales[purchase.ID] = sale
		view.Orders++
		day.Orders++
		if !ok {
			continue
		}
		view.Sales += int64(quote.Total)
		day.NetSales += int64(quote.Total)
		shipping := int64(quote.ShippingTotal)
		if quote.Discount != nil {
			for _, discount := range quote.Discount.Allocations {
				view.MarketplaceDiscounts += int64(discount.Platform)
				if strings.HasPrefix(discount.Key, "shipping:") {
					shipping -= int64(discount.Amount)
				}
			}
		}
		view.DeliveryCollections += shipping + int64(quote.PackagingTotal)
	}

	refunds := map[string][]commerce.RefundAdjustment{}
	for _, refund := range commerceData.OrderRefunds {
		sale := sales[refund.PurchaseID]
		if sale == nil || refund.At.IsZero() || refund.At.After(now) {
			continue
		}
		sale.net.NetSales -= int64(refund.Amount)
		view.Refunds += int64(refund.Amount)
		view.DeliveryCollections -= int64(refund.Shipping + refund.Packaging)
		if refund.Method == "seller-bank" {
			view.SellerRefundPayments += int64(refund.Amount)
		}
		for _, adjustment := range refund.Adjustments {
			if adjustment.ItemID != "" {
				refunds[adjustment.ItemID] = append(refunds[adjustment.ItemID], adjustment)
			}
		}
	}

	itemSales := map[string]*financeDashboardOrder{}
	for _, order := range state.Orders {
		sale := sales[order.CheckoutID]
		if sale == nil {
			sale = sales[order.PurchaseID]
		}
		if sale == nil {
			continue
		}
		for _, item := range order.Items {
			itemSales[item.ID] = sale
			line, found := financeOrderQuoteLine(sale.quote, order, item)
			row := FinanceOrderBalance{}
			if !found || (line.Markup != nil && line.CashUnitPrice == nil) || !financeOrderItemAmounts(&row, sale.quote, line, refunds[item.ID]) {
				sale.incomplete = true
				continue
			}
			sale.matchedLines++
			sale.sellerShare += row.Entitlement
		}
	}
	for _, sale := range sales {
		view.SellerShare += sale.sellerShare
		if sale.incomplete || sale.matchedLines != len(sale.quote.Lines) {
			view.IncompleteOrders++
		}
	}
	view.NetSales = view.Sales - view.Refunds

	view.addDashboardCommissions(state, itemSales, now)
	view.addDashboardGatewayCosts(state, sales, now)
	view.addDashboardBookEntries(state.FinanceBookEntries, inPeriod)
	// Delivery collections are shown separately until the allocation between carrier,
	// seller and marketplace is established. Recognized site costs are still deducted.
	view.SiteIncome = view.NetSales - view.DeliveryCollections - view.SellerShare + view.SellerCommission + view.SellerRefundPayments + view.OtherIncome
	view.Deductions = view.GatewayReportedFee + view.GatewayEstimatedFee + view.FinancingFee + view.GatewayOtherDeduction +
		view.InternalCommission + view.ReplacementCost + view.FulfillmentExpense + view.OperatingExpense + view.TaxExpense
	view.OperatingProfit = view.SiteIncome - view.Deductions

	for at := firstDay; at.Before(to) && !at.After(now); at = at.AddDate(0, 0, 1) {
		view.Days = append(view.Days, *days[at.Format(time.DateOnly)])
	}
	return view
}

func (view *FinanceDashboard) addDashboardCommissions(state Workspace, sales map[string]*financeDashboardOrder, now time.Time) {
	seller := map[string]bool{}
	for _, entry := range state.FinanceCommissionCalculations {
		if sales[entry.ItemID] == nil || entry.Currency != "IRR" || entry.OccurredAt.After(now) {
			continue
		}
		if entry.Status == finance.CommissionAccepted {
			seller[entry.ID] = true
			view.SellerCommission += entry.CommissionAmount
		} else {
			view.CommissionExceptions++
		}
	}
	for _, adjustment := range state.FinanceCommissionAdjustments {
		if seller[adjustment.CalculationID] && adjustment.Currency == "IRR" && !adjustment.CreatedAt.After(now) {
			view.SellerCommission += adjustment.Amount
		}
	}
	internal := map[string]bool{}
	for _, entry := range state.FinanceInternalCommissionCalculations {
		if sales[entry.ItemID] == nil || entry.Currency != "IRR" || entry.OccurredAt.After(now) {
			continue
		}
		if entry.Status == finance.InternalCommissionCalculated {
			internal[entry.ID] = true
			view.InternalCommission += entry.CommissionAmount
		} else {
			view.CommissionExceptions++
		}
	}
	for _, adjustment := range state.FinanceInternalCommissionAdjustments {
		if internal[adjustment.CalculationID] && adjustment.Currency == "IRR" && !adjustment.CreatedAt.After(now) {
			view.InternalCommission += adjustment.Amount
		}
	}
}

func (view *FinanceDashboard) addDashboardGatewayCosts(state Workspace, sales map[string]*financeDashboardOrder, now time.Time) {
	type statementKey struct {
		gateway string
		id      string
		amount  int64
	}
	statements := map[statementKey][]finance.StatementRow{}
	for _, row := range state.FinanceStatementRows {
		if row.SourceType != finance.StatementProviderTransaction || row.Status != "valid" || row.Direction != finance.DirectionIn || row.Currency != "IRR" || row.EffectiveAt.After(now) {
			continue
		}
		if row.ExternalID != "" {
			key := statementKey{row.GatewayID, row.ExternalID, row.Amount}
			statements[key] = append(statements[key], row)
		}
	}
	estimates := map[string]finance.GatewayReceivable{}
	for _, receivable := range state.FinanceReceivables {
		if receivable.Status == finance.ReceivableEstimated && receivable.Currency == "IRR" && !receivable.EffectiveAt.After(now) {
			estimates[receivable.PaymentAttemptID] = receivable
		}
	}
	covered := map[string]bool{}
	for _, attempt := range commerceState(&state).PaymentAttempts {
		sale := sales[attempt.PurchaseID]
		gateway := attempt.Gateway
		if sale == nil || sale.quote.ID != attempt.QuoteID || attempt.Status != "paid" || attempt.Amount <= 0 ||
			gateway == nil || gateway.VerifiedAt == nil || gateway.VerifiedAt.After(now) {
			continue
		}
		if gateway.SimulationResult != "" || gateway.Connection.Values["environment"] == "sandbox" || gateway.Connection.Values["environment"] == digipaySimulation {
			continue
		}
		covered[attempt.PurchaseID] = true
		estimate, estimated := estimates[attempt.ID]
		gatewayID := firstFinanceName(gateway.Connection.ID, gateway.Provider)
		rows := statements[statementKey{gatewayID, gateway.TrackingCode, int64(attempt.Amount)}]
		if len(rows) == 1 && (rows[0].SubGatewayID == "" || rows[0].SubGatewayID == gateway.Plan) {
			view.GatewayReportedFee += rows[0].GatewayFee + rows[0].NetworkFee
			// Statement transaction fees do not include financing or other contract deductions.
			view.FinancingFee += estimate.FinancingFee
			view.GatewayOtherDeduction += estimate.OtherDeduction
			if estimate.FinancingFee != 0 || estimate.OtherDeduction != 0 {
				view.EstimatedGatewayPayments++
			}
		} else if estimated {
			view.GatewayEstimatedFee += estimate.GatewayFee
			view.FinancingFee += estimate.FinancingFee
			view.GatewayOtherDeduction += estimate.OtherDeduction
			view.EstimatedGatewayPayments++
		} else {
			view.UnpricedGatewayPayments++
		}
	}
	for id, sale := range sales {
		if !covered[id] && sale.quote.PaymentMethod.Kind == gatewayMethodKind && gatewayFunds(&sale.quote) > 0 {
			view.UnpricedGatewayPayments++
		}
	}
}

func dashboardBookType(entry finance.BookEntry, byID map[string]finance.BookEntry) string {
	for visited := 0; visited < len(byID); visited++ {
		ref := firstFinanceName(entry.ReversesEntryID, entry.AdjustsEntryID)
		if ref == "" {
			return entry.EntryType
		}
		entry = byID[ref]
	}
	return ""
}

func (view *FinanceDashboard) addDashboardBookEntries(entries []finance.BookEntry, inPeriod func(time.Time) bool) {
	byID := make(map[string]finance.BookEntry, len(entries))
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	for _, entry := range entries {
		if entry.Status != finance.BookPosted || entry.Currency != "IRR" || !inPeriod(entry.EffectiveAt) {
			continue
		}
		pos := entry.FromAccountID == ""
		kind := dashboardBookType(entry, byID)
		if (entry.FromAccountID == "") == (entry.ToAccountID == "") {
			continue
		}
		var total *int64
		switch kind {
		case finance.BookOperatingExpense:
			total = &view.OperatingExpense
		case finance.BookFulfillmentExpense:
			total = &view.FulfillmentExpense
		case finance.BookTaxExpense:
			total = &view.TaxExpense
		case finance.BookOtherIncome:
			total = &view.OtherIncome
		default:
			view.UnclassifiedBookEntries++
			continue
		}
		view.ClassifiedBookEntries++
		if pos == (kind == finance.BookOtherIncome) {
			*total += entry.Amount
		} else {
			*total -= entry.Amount
		}
	}
}
