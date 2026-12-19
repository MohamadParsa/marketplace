package finance

import "time"

const (
	CommissionAccepted  = "accepted"
	CommissionException = "exception"

	CommissionAdjustmentCancellation = "cancellation"
	CommissionAdjustmentReturn       = "return"
)

// CommissionRate is an immutable, date-bounded rate for one exact catalog category.
// Category inheritance is intentionally left to a later product decision.
type CommissionRate struct {
	ID             string     `json:"id"`
	CategoryID     string     `json:"category_id"`
	RateBPS        int64      `json:"rate_bps"`
	Version        int        `json:"version"`
	ValidFrom      time.Time  `json:"valid_from"`
	ValidTo        *time.Time `json:"valid_to,omitempty"`
	Active         bool       `json:"active"`
	IdempotencyKey string     `json:"idempotency_key,omitempty"`
	Fingerprint    string     `json:"fingerprint,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	CreatedBy      string     `json:"created_by"`
}

// CommissionCalculation snapshots every input that determines a commission.
// It never changes when a later rate or offer changes.
type CommissionCalculation struct {
	ProfileID              string                `json:"profile_id,omitempty"`
	ProfileVersion         int                   `json:"profile_version,omitempty"`
	Components             []CommissionComponent `json:"components,omitempty"`
	ID                     string                `json:"id"`
	EventID                string                `json:"event_id"`
	Source                 string                `json:"source"`
	SourceVersion          int                   `json:"source_version"`
	OrderID                string                `json:"order_id"`
	PurchaseID             string                `json:"purchase_id"`
	ItemID                 string                `json:"item_id"`
	StoreID                string                `json:"store_id"`
	CategoryID             string                `json:"category_id"`
	RateID                 string                `json:"rate_id,omitempty"`
	RateVersion            int                   `json:"rate_version,omitempty"`
	RateBPS                int64                 `json:"rate_bps,omitempty"`
	Currency               string                `json:"currency"`
	SaleUnitAmount         int64                 `json:"sale_unit_amount"`
	SaleAmount             int64                 `json:"sale_amount,omitempty"`
	Quantity               int                   `json:"quantity"`
	BaseAmount             int64                 `json:"base_amount"`
	CommissionAmount       int64                 `json:"commission_amount"`
	PurchaseCostUnitAmount *int64                `json:"purchase_cost_unit_amount,omitempty"`
	Status                 string                `json:"status"`
	ExceptionCode          string                `json:"exception_code,omitempty"`
	PayloadHash            string                `json:"payload_hash"`
	OccurredAt             time.Time             `json:"occurred_at"`
	CalculatedAt           time.Time             `json:"calculated_at"`
	CreatedBy              string                `json:"created_by"`
}

// CommissionAdjustment is a separate, referential record for cancellation or return.
// Its amount is supplied by the policy owner and does not mutate the calculation.
type CommissionAdjustment struct {
	ID             string    `json:"id"`
	CalculationID  string    `json:"calculation_id"`
	OrderID        string    `json:"order_id"`
	ItemID         string    `json:"item_id"`
	Kind           string    `json:"kind"`
	Amount         int64     `json:"amount"`
	Quantity       int       `json:"quantity"`
	Currency       string    `json:"currency"`
	Reason         string    `json:"reason"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
	CreatedBy      string    `json:"created_by"`
}
