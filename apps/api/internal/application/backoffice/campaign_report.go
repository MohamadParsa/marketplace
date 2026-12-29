package backoffice

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type CampaignReportRow struct {
	ID           string          `json:"id"`
	Day          string          `json:"day"`
	Source       string          `json:"source"`
	Medium       string          `json:"medium"`
	Campaign     string          `json:"campaign"`
	Content      string          `json:"content,omitempty"`
	Visits       int             `json:"visits"`
	Paid         int             `json:"paid"`
	NewCustomers int             `json:"new_customers"`
	Cancelled    int             `json:"cancelled"`
	RevenueRial  commerce.Amount `json:"revenue_rial"`
	RefundRial   commerce.Amount `json:"refund_rial"`
}

type CampaignReportLine struct {
	ID        string          `json:"id"`
	Day       string          `json:"day"`
	Source    string          `json:"source"`
	Medium    string          `json:"medium"`
	Campaign  string          `json:"campaign"`
	Store     string          `json:"store"`
	Product   string          `json:"product"`
	SKU       string          `json:"sku"`
	Quantity  int             `json:"quantity"`
	GrossRial commerce.Amount `json:"gross_rial"`
}

type CampaignReport struct {
	Rows  []CampaignReportRow  `json:"rows"`
	Lines []CampaignReportLine `json:"lines"`
}

func (s *Service) UseCampaignLogs(scanner operationlog.Scanner) {
	s.campaignScanner = scanner
}

func (s *Service) ReadCampaignReport(ctx context.Context, actor identity.User, q operationlog.Query, model string) (CampaignReport, error) {
	if _, err := s.logAdmin(ctx, actor); err != nil {
		return CampaignReport{}, err
	}
	if q.Validate() != nil || q.Cursor != "" || (model != "first" && model != "last") {
		return CampaignReport{}, ErrInvalid
	}
	result := CampaignReport{Rows: []CampaignReportRow{}, Lines: []CampaignReportLine{}}
	scanner := s.campaignScanner
	if scanner == nil {
		scanner = s.operationScanner
	}
	if scanner == nil || s.operationLogs.Environment() != "test" && s.operationLogs.Environment() != "local" {
		return result, nil
	}
	q.Type, q.Outcome, q.Environment = "behavior", "succeeded", s.operationLogs.Environment()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	rows := map[string]*CampaignReportRow{}
	paid := map[string]string{}
	seen := map[string]bool{}
	location := time.FixedZone("Tehran", 3*3600+30*60)
	err := scanner.Scan(ctx, q, func(e operationlog.Event) {
		touch, _ := e.Attributes["campaign_"+model].(string)
		if !operationlog.ValidCampaignTouch(touch) || seen[e.EventID] {
			return
		}
		if e.EventName != "product.viewed" && e.EventName != "campaign.landed" && e.EventName != "checkout.paid" {
			return
		}
		seen[e.EventID] = true
		fields := strings.Split(touch, "|")
		day := e.RecordedAt.In(location).Format("2006-01-02")
		key := day + "|" + strings.Join(fields[:3], "|")
		if e.EventName == "checkout.paid" {
			if _, duplicate := paid[e.PurchaseID]; e.PurchaseID == "" || duplicate {
				return
			}
			paid[e.PurchaseID] = key
		}
		if rows[key] == nil {
			rows[key] = &CampaignReportRow{ID: key, Day: day, Source: fields[0], Medium: fields[1], Campaign: fields[2]}
		}
		if e.EventName == "checkout.paid" {
			rows[key].Paid++
			amount, _ := e.Attributes["amount"].(string)
			if parsed, err := commerce.ParseToman(amount); err == nil {
				rows[key].RevenueRial += parsed
			}
		} else {
			rows[key].Visits++
		}
	})
	if err != nil {
		return CampaignReport{}, err
	}
	if len(paid) != 0 {
		w, err := s.repository.Snapshot(ctx)
		if err != nil {
			return CampaignReport{}, err
		}
		result.Lines = addCampaignFinancialContext(w, rows, paid)
	}
	for _, row := range rows {
		result.Rows = append(result.Rows, *row)
	}
	slices.SortFunc(result.Rows, func(a, b CampaignReportRow) int {
		if a.Day != b.Day {
			return strings.Compare(b.Day, a.Day)
		}
		return strings.Compare(a.ID, b.ID)
	})
	return result, nil
}

func addCampaignFinancialContext(w Workspace, rows map[string]*CampaignReportRow, paid map[string]string) []CampaignReportLine {
	result := []CampaignReportLine{}
	if w.Commerce == nil {
		return result
	}
	first := map[string]commerce.Purchase{}
	quotes := map[string]commerce.Quote{}
	stores, variants := map[string]string{}, map[string]string{}
	for _, store := range w.Stores {
		stores[store.ID] = store.Name
	}
	for _, variant := range w.Variants {
		variants[variant.ID] = variant.SKU
	}
	for _, q := range w.Commerce.Quotes {
		quotes[q.ID] = q
	}
	for _, p := range w.Commerce.Purchases {
		if p.ConfirmedAt == nil || p.UserID == "" {
			continue
		}
		old := first[p.UserID]
		if old.ConfirmedAt == nil || p.ConfirmedAt.Before(*old.ConfirmedAt) {
			first[p.UserID] = p
		}
	}
	for _, refund := range w.Commerce.OrderRefunds {
		if row := rows[paid[refund.PurchaseID]]; row != nil && refund.SettlementStatus != "cancelled" {
			row.RefundRial += refund.Amount
		}
	}
	lines := map[string]*CampaignReportLine{}
	for _, p := range w.Commerce.Purchases {
		key := paid[p.ID]
		row := rows[key]
		if row == nil {
			continue
		}
		if first[p.UserID].ID == p.ID {
			row.NewCustomers++
		}
		if p.CancelledAt != nil || p.Status == "cancelled" {
			row.Cancelled++
		}
		for _, line := range quotes[p.QuoteID].Lines {
			detail := key + "|" + line.StoreID + "|" + line.VariantID
			if lines[detail] == nil {
				lines[detail] = &CampaignReportLine{ID: hashToken(detail), Day: row.Day, Source: row.Source, Medium: row.Medium, Campaign: row.Campaign,
					Store: stores[line.StoreID], Product: line.Name, SKU: variants[line.VariantID]}
			}
			lines[detail].Quantity += line.Quantity
			lines[detail].GrossRial += line.UnitPrice * commerce.Amount(line.Quantity)
		}
	}
	for _, line := range lines {
		result = append(result, *line)
	}
	slices.SortFunc(result, func(a, b CampaignReportLine) int {
		if a.Day != b.Day {
			return strings.Compare(b.Day, a.Day)
		}
		return strings.Compare(a.Source+"|"+a.Store+"|"+a.SKU, b.Source+"|"+b.Store+"|"+b.SKU)
	})
	return result
}
