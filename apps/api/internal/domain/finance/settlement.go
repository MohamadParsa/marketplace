package finance

import "time"

const (
	SettlementKindSellerRecovery       = "seller_return_recovery"
	SettlementSourceSellerRecovery     = "seller_overpayment"
	SettlementKindSellerPayout         = "seller_payout"
	SettlementKindSellerCommission     = "seller_commission_collection"
	SettlementKindInternalCommission   = "internal_commission_payout"
	SettlementDraft                    = "draft"
	SettlementCancelled                = "cancelled"
	SettlementApproved                 = "approved"
	SettlementPartial                  = "partial"
	SettlementSettled                  = "settled"
	SettlementPaymentExternal          = "external"
	SettlementPaymentOffset            = "offset"
	SettlementPaymentMixed             = "mixed"
	SettlementSourceSellerItem         = "seller_item"
	SettlementSourceSellerCommission   = "seller_commission"
	SettlementSourceInternalCommission = "internal_commission"
	SettlementSourceSellerAdjustment   = "seller_adjustment"
	SettlementSourceInternalAdjustment = "internal_adjustment"
)

type SettlementLine struct {
	ID           string `json:"id"`
	SourceType   string `json:"source_type"`
	SourceID     string `json:"source_id"`
	SourceAmount int64  `json:"source_amount"`
	Amount       int64  `json:"amount"`
	Currency     string `json:"currency"`
}

type SettlementDocument struct {
	ManagedEligibility bool             `json:"managed_eligibility,omitempty"`
	ID                 string           `json:"id"`
	Kind               string           `json:"kind"`
	PartyID            string           `json:"party_id"`
	Currency           string           `json:"currency"`
	Status             string           `json:"status"`
	TotalAmount        int64            `json:"total_amount"`
	AllocatedAmount    int64            `json:"allocated_amount"`
	PaidAmount         int64            `json:"paid_amount"`
	ExternalPaid       int64            `json:"external_paid"`
	OffsetPaid         int64            `json:"offset_paid"`
	RemainingAmount    int64            `json:"remaining_amount"`
	ExceptionCode      string           `json:"exception_code,omitempty"`
	Lines              []SettlementLine `json:"lines"`
	IdempotencyKey     string           `json:"idempotency_key"`
	Fingerprint        string           `json:"fingerprint"`
	CreatedAt          time.Time        `json:"created_at"`
	CreatedBy          string           `json:"created_by"`
	ApprovedAt         *time.Time       `json:"approved_at,omitempty"`
	CancelledAt        *time.Time       `json:"cancelled_at,omitempty"`
	ApprovedBy         string           `json:"approved_by,omitempty"`
	Version            int              `json:"version"`
}

type PaymentAllocation struct {
	LineID         string `json:"line_id"`
	ExternalAmount int64  `json:"external_amount"`
	OffsetAmount   int64  `json:"offset_amount"`
}

type PayoutReceipt struct {
	PaymentID string `json:"payment_id"`
	Data      []byte `json:"data"`
}

type SettlementPayment struct {
	ReceiptHash       string              `json:"receipt_hash,omitempty"`
	EffectiveAt       time.Time           `json:"effective_at,omitempty"`
	Allocations       []PaymentAllocation `json:"allocations,omitempty"`
	ID                string              `json:"id"`
	SettlementID      string              `json:"settlement_id"`
	Mode              string              `json:"mode"`
	Amount            int64               `json:"amount"`
	ExternalAmount    int64               `json:"external_amount"`
	OffsetAmount      int64               `json:"offset_amount"`
	Currency          string              `json:"currency"`
	ExternalReference string              `json:"external_reference,omitempty"`
	PolicyReference   string              `json:"policy_reference,omitempty"`
	IdempotencyKey    string              `json:"idempotency_key"`
	Fingerprint       string              `json:"fingerprint"`
	Status            string              `json:"status"`
	CreatedAt         time.Time           `json:"created_at"`
	CreatedBy         string              `json:"created_by"`
}
