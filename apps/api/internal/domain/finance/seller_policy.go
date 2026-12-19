package finance

import "time"

type SellerPolicy struct {
	ID                    string     `json:"id"`
	StoreID               string     `json:"store_id"`
	Version               int        `json:"version"`
	Days                  int        `json:"days"`
	DayBasis              string     `json:"day_basis"`
	CycleMode             string     `json:"cycle_mode,omitempty"`
	Anchor                string     `json:"anchor"`
	RequireGatewayReceipt bool       `json:"require_gateway_receipt"`
	WorkingWeekdays       []int      `json:"working_weekdays,omitempty"`
	Holidays              []string   `json:"holidays,omitempty"`
	MoveHoliday           bool       `json:"move_holiday"`
	ValidFrom             time.Time  `json:"valid_from"`
	ValidTo               *time.Time `json:"valid_to,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	CreatedBy             string     `json:"created_by"`
}
