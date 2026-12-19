package commerce

import "time"

const MessageRetries = 3

// Message is private durable outbox data, never a storefront/workspace projection.
type Message struct {
	BaleGroupID      string           `json:"bale_group_id,omitempty"`
	RecipientUserID  string           `json:"recipient_user_id,omitempty"`
	StoreID          string           `json:"store_id,omitempty"`
	StoreOrderAlert  bool             `json:"store_order_alert,omitempty"`
	FallbackFromBale bool             `json:"fallback_from_bale,omitempty"`
	ID               string           `json:"id"`
	Event            string           `json:"event"`
	PurchaseNumber   int64            `json:"purchase_number"`
	Channel          string           `json:"channel"`
	Recipient        string           `json:"recipient"`
	Text             string           `json:"text"`
	Status           string           `json:"status"`
	Attempts         int              `json:"attempts"`
	DueAt            time.Time        `json:"due_at"`
	LeaseUntil       time.Time        `json:"lease_until"`
	Lease            string           `json:"lease"`
	CreatedAt        time.Time        `json:"created_at"`
	History          []MessageAttempt `json:"history"`
}
type MessageAttempt struct {
	At         time.Time `json:"at"`
	Outcome    string    `json:"outcome"`
	ProviderID string    `json:"provider_id,omitempty"`
}
