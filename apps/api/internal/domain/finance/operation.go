package finance

import "time"

const (
	OperationOrderPlaced       = "order.placed"
	OperationOrderCancelled    = "order.cancelled"
	OperationPaymentSucceeded  = "payment.succeeded"
	OperationPaymentFailed     = "payment.failed"
	OperationRefundCreated     = "refund.created"
	OperationReplacementLinked = "replacement.linked"

	OperationAccepted = "accepted"
	OperationPending  = "pending"
)

// Operation is the immutable financial projection of an operational event.
// It keeps source identifiers and versions together without mutating the source aggregate.
type Operation struct {
	ID                     string    `json:"id"`
	EventID                string    `json:"event_id"`
	EventType              string    `json:"event_type"`
	Source                 string    `json:"source"`
	SchemaVersion          int       `json:"schema_version"`
	SourceVersion          int       `json:"source_version"`
	OrderID                string    `json:"order_id,omitempty"`
	PurchaseID             string    `json:"purchase_id,omitempty"`
	ItemID                 string    `json:"item_id,omitempty"`
	StoreID                string    `json:"store_id,omitempty"`
	QuoteID                string    `json:"quote_id,omitempty"`
	PaymentAttemptID       string    `json:"payment_attempt_id,omitempty"`
	TransferID             string    `json:"transfer_id,omitempty"`
	PaymentSource          string    `json:"payment_source,omitempty"`
	GatewayID              string    `json:"gateway_id,omitempty"`
	SubGatewayID           string    `json:"sub_gateway_id,omitempty"`
	Currency               string    `json:"currency,omitempty"`
	Amount                 int64     `json:"amount,omitempty"`
	SaleUnitAmount         int64     `json:"sale_unit_amount,omitempty"`
	PurchaseCostUnitAmount *int64    `json:"purchase_cost_unit_amount,omitempty"`
	Quantity               int       `json:"quantity,omitempty"`
	Status                 string    `json:"status"`
	ExceptionCode          string    `json:"exception_code,omitempty"`
	PayloadHash            string    `json:"payload_hash"`
	OccurredAt             time.Time `json:"occurred_at"`
	ReceivedAt             time.Time `json:"received_at"`
}
