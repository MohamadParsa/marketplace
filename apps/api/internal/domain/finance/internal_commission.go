package finance

import "time"

const (
	InternalCommissionRoleOperator       = "operator"
	InternalCommissionRoleRepresentative = "representative"
	InternalCommissionRoleSupervisor     = "supervisor"

	InternalCommissionCalculated  = "calculated"
	InternalCommissionException   = "exception"
	InternalCommissionDebtPending = "pending_policy"

	InternalCommissionAdjustmentCancellation = "cancellation"
	InternalCommissionAdjustmentReturn       = "return"
)

// InternalCommissionRate is a date-bounded rate for one store, category and role.
// It is separate from seller commission and gateway fees.
type InternalCommissionRate struct {
	ID             string     `json:"id"`
	StoreID        string     `json:"store_id"`
	CategoryID     string     `json:"category_id"`
	Role           string     `json:"role"`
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

// InternalCommissionAssignment snapshots who held a role for a store/category.
type InternalCommissionAssignment struct {
	ID             string     `json:"id"`
	PersonID       string     `json:"person_id"`
	StoreID        string     `json:"store_id"`
	CategoryID     string     `json:"category_id"`
	Role           string     `json:"role"`
	Version        int        `json:"version"`
	ValidFrom      time.Time  `json:"valid_from"`
	ValidTo        *time.Time `json:"valid_to,omitempty"`
	Active         bool       `json:"active"`
	IdempotencyKey string     `json:"idempotency_key,omitempty"`
	Fingerprint    string     `json:"fingerprint,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	CreatedBy      string     `json:"created_by"`
}

// InternalCommissionCalculation is an immutable snapshot. Debt posting and entitlement remain separate.
type InternalCommissionCalculation struct {
	ID                      string    `json:"id"`
	EventID                 string    `json:"event_id"`
	Source                  string    `json:"source"`
	SourceVersion           int       `json:"source_version"`
	CommissionCalculationID string    `json:"commission_calculation_id,omitempty"`
	OrderID                 string    `json:"order_id"`
	PurchaseID              string    `json:"purchase_id,omitempty"`
	ItemID                  string    `json:"item_id"`
	StoreID                 string    `json:"store_id"`
	CategoryID              string    `json:"category_id"`
	PersonID                string    `json:"person_id,omitempty"`
	Role                    string    `json:"role"`
	AssignmentID            string    `json:"assignment_id,omitempty"`
	AssignmentVersion       int       `json:"assignment_version,omitempty"`
	RateID                  string    `json:"rate_id,omitempty"`
	RateVersion             int       `json:"rate_version,omitempty"`
	RateBPS                 int64     `json:"rate_bps,omitempty"`
	Currency                string    `json:"currency"`
	SaleUnitAmount          int64     `json:"sale_unit_amount"`
	Quantity                int       `json:"quantity"`
	BaseAmount              int64     `json:"base_amount"`
	CommissionAmount        int64     `json:"commission_amount"`
	Status                  string    `json:"status"`
	DebtStatus              string    `json:"debt_status"`
	ExceptionCode           string    `json:"exception_code,omitempty"`
	PayloadHash             string    `json:"payload_hash"`
	OccurredAt              time.Time `json:"occurred_at"`
	CalculatedAt            time.Time `json:"calculated_at"`
	CreatedBy               string    `json:"created_by"`
}

// InternalCommissionAdjustment is a separate cancellation or return record.
type InternalCommissionAdjustment struct {
	ID             string    `json:"id"`
	CalculationID  string    `json:"calculation_id"`
	OrderID        string    `json:"order_id"`
	ItemID         string    `json:"item_id"`
	PersonID       string    `json:"person_id,omitempty"`
	Role           string    `json:"role"`
	Kind           string    `json:"kind"`
	Amount         int64     `json:"amount"`
	Quantity       int       `json:"quantity"`
	Currency       string    `json:"currency"`
	Reason         string    `json:"reason"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
	CreatedBy      string    `json:"created_by"`
}
