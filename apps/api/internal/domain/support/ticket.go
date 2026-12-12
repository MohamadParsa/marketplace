package support

import "time"

const (
	TicketGeneral    = "general"
	TicketOrder      = "order"
	TicketNew        = "new"
	TicketInProgress = "in-progress"
	TicketWaiting    = "waiting-customer"
	TicketClosed     = "closed"
)

type TicketMessage struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type TicketSummary struct {
	ID                  string    `json:"id"`
	Kind                string    `json:"kind"`
	Subject             string    `json:"subject"`
	Status              string    `json:"status"`
	Assignee            string    `json:"assignee,omitempty"`
	PurchaseID          string    `json:"purchase_id,omitempty"`
	PurchaseNumber      string    `json:"purchase_number,omitempty"`
	ShipmentID          string    `json:"shipment_id,omitempty"`
	ItemID              string    `json:"item_id,omitempty"`
	RelatedLabel        string    `json:"related_label,omitempty"`
	DisplayRelatedLabel string    `json:"display_related_label,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
	Version             int       `json:"version"`
}

type Ticket struct {
	TicketSummary
	CustomerID string          `json:"customer_id"`
	Messages   []TicketMessage `json:"messages"`
}
