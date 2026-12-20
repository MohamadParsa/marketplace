package finance

import "time"

const (
	StatementBank                = "bank"
	StatementProvider            = "provider"
	StatementProviderTransaction = "provider_transaction"
	StatementPreview             = "preview"
	StatementImported            = "imported"
	StatementInvalid             = "invalid"
	StatementDuplicate           = "duplicate"
	DirectionIn                  = "in"
	DirectionOut                 = "out"
)

const StatementCancelled = "cancelled"

type StatementBatch struct {
	ID            string    `json:"id"`
	SourceType    string    `json:"source_type"`
	AccountID     string    `json:"account_id,omitempty"`
	ProviderID    string    `json:"provider_id,omitempty"`
	FileName      string    `json:"file_name,omitempty"`
	FileHash      string    `json:"file_hash"`
	Currency      string    `json:"currency"`
	Status        string    `json:"status"`
	RowCount      int       `json:"row_count"`
	InvalidCount  int       `json:"invalid_count"`
	ImportedCount int       `json:"imported_count"`
	SkippedCount  int       `json:"skipped_count,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	CreatedBy     string    `json:"created_by"`
}

type StatementRow struct {
	ID              string    `json:"id"`
	BatchID         string    `json:"batch_id"`
	RowNumber       int       `json:"row_number"`
	ExternalID      string    `json:"external_id,omitempty"`
	SourceType      string    `json:"source_type,omitempty"`
	OrderReference  string    `json:"order_reference,omitempty"`
	GatewayFee      int64     `json:"gateway_fee,omitempty"`
	NetworkFee      int64     `json:"network_fee,omitempty"`
	EffectiveAt     time.Time `json:"effective_at"`
	Amount          int64     `json:"amount"`
	Currency        string    `json:"currency"`
	Reference       string    `json:"reference"`
	Direction       string    `json:"direction"`
	ProviderBatchID string    `json:"provider_batch_id,omitempty"`
	GatewayID       string    `json:"gateway_id,omitempty"`
	SubGatewayID    string    `json:"sub_gateway_id,omitempty"`
	Status          string    `json:"status"`
	ErrorCode       string    `json:"error_code,omitempty"`
	Fingerprint     string    `json:"fingerprint"`
}
