package finance

import "time"

const (
	ReconciliationUnmatched = "unmatched"
	ReconciliationPartial   = "partial"
	ReconciliationMatched   = "matched"
	ReconciliationException = "exception"
)

type ReceiptOrderShare struct {
	OrderID string `json:"order_id"`
	Amount  int64  `json:"amount"`
}

type ReconciliationAllocation struct {
	OrderShares    []ReceiptOrderShare `json:"order_shares,omitempty"`
	ID             string              `json:"id"`
	ReceivableID   string              `json:"receivable_id"`
	StatementRowID string              `json:"statement_row_id"`
	Amount         int64               `json:"amount"`
	Currency       string              `json:"currency"`
	Reason         string              `json:"reason"`
	IdempotencyKey string              `json:"idempotency_key"`
	CreatedAt      time.Time           `json:"created_at"`
	CreatedBy      string              `json:"created_by"`
	CancelledAt    *time.Time          `json:"cancelled_at,omitempty"`
	CancelReason   string              `json:"cancel_reason,omitempty"`
}
