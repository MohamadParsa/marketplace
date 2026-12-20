package finance

import "time"

const (
	AccountBank    = "bank"
	AccountCash    = "cash"
	AccountPartner = "partner"

	BookDraft     = "draft"
	BookCancelled = "cancelled"
	BookPosted    = "posted"

	BookOperatingExpense   = "operating_expense"
	BookFulfillmentExpense = "fulfillment_expense"
	BookTaxExpense         = "tax_expense"
	BookOtherIncome        = "other_site_income"

	PostingFrom = "from"
	PostingTo   = "to"
)

type Account struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`
	Currency      string    `json:"currency"`
	PartyID       string    `json:"party_id,omitempty"`
	BankName      string    `json:"bank_name,omitempty"`
	BankRef       string    `json:"bank_ref,omitempty"`
	IBAN          string    `json:"iban,omitempty"`
	CardNumber    string    `json:"card_number,omitempty"`
	AccountNumber string    `json:"account_number,omitempty"`
	Description   string    `json:"description,omitempty"`
	Active        bool      `json:"active"`
	Version       int       `json:"version"`
	CreatedAt     time.Time `json:"created_at"`
	CreatedBy     string    `json:"created_by"`
}

type BookEntry struct {
	ID              string     `json:"id"`
	EntryType       string     `json:"entry_type"`
	Status          string     `json:"status"`
	Amount          int64      `json:"amount"`
	Currency        string     `json:"currency"`
	FromAccountID   string     `json:"from_account_id,omitempty"`
	ToAccountID     string     `json:"to_account_id,omitempty"`
	PartyID         string     `json:"party_id,omitempty"`
	EffectiveAt     time.Time  `json:"effective_at"`
	BankReference   string     `json:"bank_reference,omitempty"`
	Description     string     `json:"description,omitempty"`
	AttachmentID    string     `json:"attachment_id,omitempty"`
	IdempotencyKey  string     `json:"idempotency_key,omitempty"`
	Fingerprint     string     `json:"fingerprint"`
	CreatedAt       time.Time  `json:"created_at"`
	CreatedBy       string     `json:"created_by"`
	PostedAt        *time.Time `json:"posted_at,omitempty"`
	PostedBy        string     `json:"posted_by,omitempty"`
	ReversesEntryID string     `json:"reverses_entry_id,omitempty"`
	AdjustsEntryID  string     `json:"adjusts_entry_id,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	Version         int        `json:"version"`
}

type Posting struct {
	ID        string    `json:"id"`
	EntryID   string    `json:"entry_id"`
	AccountID string    `json:"account_id"`
	Side      string    `json:"side"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	PostedAt  time.Time `json:"posted_at"`
}
