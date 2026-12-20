package finance

import "time"

type CommissionItem struct {
	MarkupTaxBPS int64  `json:"markup_tax_bps,omitempty"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	Basis        string `json:"basis"`
	Active       bool   `json:"active"`
}

type CommissionProfileRate struct {
	MarkupTaxBPS       int64  `json:"markup_tax_bps,omitempty"`
	IncludeDescendants bool   `json:"include_descendants,omitempty"`
	ItemID             string `json:"item_id"`
	Name               string `json:"name"`
	Basis              string `json:"basis"`
	CategoryID         string `json:"category_id,omitempty"`
	RateBPS            int64  `json:"rate_bps"`
}

type CommissionProfile struct {
	ID        string                  `json:"id"`
	StoreID   string                  `json:"store_id"`
	Version   int                     `json:"version"`
	Rates     []CommissionProfileRate `json:"rates"`
	ValidFrom time.Time               `json:"valid_from"`
	ValidTo   *time.Time              `json:"valid_to,omitempty"`
	CreatedAt time.Time               `json:"created_at"`
	CreatedBy string                  `json:"created_by"`
}

type CommissionComponent struct {
	ItemID     string `json:"item_id"`
	Name       string `json:"name"`
	Basis      string `json:"basis"`
	RateBPS    int64  `json:"rate_bps"`
	BaseAmount int64  `json:"base_amount"`
	Amount     int64  `json:"amount"`
}
