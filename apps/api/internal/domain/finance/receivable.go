package finance

import "time"

const (
	ReceivableEstimated = "estimated"
	ReceivableException = "exception"
	DueCalendar         = "calendar"
	DueWorking          = "working"
)

type GatewayContract struct {
	ID                  string     `json:"id"`
	IdempotencyKey      string     `json:"idempotency_key,omitempty"`
	Fingerprint         string     `json:"fingerprint,omitempty"`
	GatewayID           string     `json:"gateway_id"`
	SubGatewayID        string     `json:"sub_gateway_id,omitempty"`
	Name                string     `json:"name"`
	Currency            string     `json:"currency"`
	GatewayFeeBPS       int64      `json:"gateway_fee_bps"`
	GatewayFixedFee     int64      `json:"gateway_fixed_fee"`
	GatewayMinFee       int64      `json:"gateway_min_fee,omitempty"`
	GatewayMaxFee       int64      `json:"gateway_max_fee,omitempty"`
	MaximumTransaction  int64      `json:"maximum_transaction,omitempty"`
	SettlementMode      string     `json:"settlement_mode,omitempty"`
	FinancingFeeBPS     int64      `json:"financing_fee_bps"`
	FinancingFixedFee   int64      `json:"financing_fixed_fee"`
	OtherDeductionBPS   int64      `json:"other_deduction_bps"`
	OtherFixedDeduction int64      `json:"other_fixed_deduction"`
	DueDays             *int       `json:"due_days,omitempty"`
	DueDayBasis         string     `json:"due_day_basis,omitempty"`
	WorkingWeekdays     []int      `json:"working_weekdays,omitempty"`
	SettlementWeekdays  []int      `json:"settlement_weekdays,omitempty"`
	SettlementMonthDays []int      `json:"settlement_month_days,omitempty"`
	MonthCalendar       string     `json:"month_calendar,omitempty"`
	MissingMonthDay     string     `json:"missing_month_day,omitempty"`
	HolidayPolicy       string     `json:"holiday_policy,omitempty"`
	TimeZone            string     `json:"time_zone,omitempty"`
	CutoffHour          *int       `json:"cutoff_hour,omitempty"`
	Holidays            []string   `json:"holidays,omitempty"`
	FallbackEnabled     bool       `json:"fallback_enabled"`
	ValidFrom           time.Time  `json:"valid_from"`
	ValidTo             *time.Time `json:"valid_to,omitempty"`
	Version             int        `json:"version"`
	Active              bool       `json:"active"`
	CreatedAt           time.Time  `json:"created_at"`
	CreatedBy           string     `json:"created_by"`
}

type GatewayReceivable struct {
	ID               string     `json:"id"`
	OperationID      string     `json:"operation_id"`
	PaymentAttemptID string     `json:"payment_attempt_id"`
	OrderID          string     `json:"order_id,omitempty"`
	PurchaseID       string     `json:"purchase_id,omitempty"`
	GatewayID        string     `json:"gateway_id"`
	SubGatewayID     string     `json:"sub_gateway_id,omitempty"`
	ContractID       string     `json:"contract_id,omitempty"`
	ContractVersion  int        `json:"contract_version,omitempty"`
	Currency         string     `json:"currency"`
	GrossAmount      int64      `json:"gross_amount"`
	GatewayFee       int64      `json:"gateway_fee"`
	FinancingFee     int64      `json:"financing_fee"`
	OtherDeduction   int64      `json:"other_deduction"`
	TotalDeduction   int64      `json:"total_deduction"`
	NetAmount        int64      `json:"net_amount"`
	Status           string     `json:"status"`
	ExceptionCode    string     `json:"exception_code,omitempty"`
	ExceptionReason  string     `json:"exception_reason,omitempty"`
	EffectiveAt      time.Time  `json:"effective_at"`
	ExpectedAt       *time.Time `json:"expected_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	ReprojectedAt    *time.Time `json:"reprojected_at,omitempty"`
}
