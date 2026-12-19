package commerce

import "time"

const MessageRetries = 3
const MessageAwaitingSMSTemplate = "awaiting-sms-template"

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
	SMS              *OrderSMSMessage `json:"sms,omitempty"`
	Status           string           `json:"status"`
	Attempts         int              `json:"attempts"`
	DueAt            time.Time        `json:"due_at"`
	LeaseUntil       time.Time        `json:"lease_until"`
	Lease            string           `json:"lease"`
	CreatedAt        time.Time        `json:"created_at"`
	History          []MessageAttempt `json:"history"`
}
type OrderSMSMessage struct {
	TemplateKey string            `json:"template_key"`
	Values      map[string]string `json:"values"`
	Delivery    *SMSDelivery      `json:"-"`
}
type SMSDelivery struct {
	TemplateID int32
	Parameters []SMSValue
}
type SMSValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type MessageAttempt struct {
	At         time.Time `json:"at"`
	Outcome    string    `json:"outcome"`
	ProviderID string    `json:"provider_id,omitempty"`
}
