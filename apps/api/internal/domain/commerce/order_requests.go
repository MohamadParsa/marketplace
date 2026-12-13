package commerce

import "time"

type ReturnUnit struct {
	Index              int        `json:"index"`
	ReceivedAt         *time.Time `json:"received_at,omitempty"`
	ReceivedBy         string     `json:"received_by,omitempty"`
	InspectedAt        *time.Time `json:"inspected_at,omitempty"`
	InspectedBy        string     `json:"inspected_by,omitempty"`
	Condition          string     `json:"condition,omitempty"`
	Restocked          bool       `json:"restocked,omitempty"`
	RefundID           string     `json:"refund_id,omitempty"`
	ReplacementID      string     `json:"replacement_id,omitempty"`
	DispatchReference  string     `json:"dispatch_reference,omitempty"`
	DispatchRecordedAt *time.Time `json:"dispatch_recorded_at,omitempty"`
	InventoryRecorded  bool       `json:"inventory_recorded,omitempty"`
	ForwardTracking    string     `json:"forward_tracking,omitempty"`
	ForwardedAt        *time.Time `json:"forwarded_at,omitempty"`
	ForwardReceivedAt  *time.Time `json:"forward_received_at,omitempty"`
}

type ReturnLine struct {
	Destination              string       `json:"destination"`
	ReturnTracking           string       `json:"return_tracking,omitempty"`
	ReturnShippingPayer      string       `json:"return_shipping_payer,omitempty"`
	ReplacementShippingPayer string       `json:"replacement_shipping_payer,omitempty"`
	Units                    []ReturnUnit `json:"units"`
}

type OrderRequestItem struct {
	Reason      string      `json:"reason,omitempty"`
	Return      *ReturnLine `json:"return,omitempty"`
	OrderID     string      `json:"order_id"`
	ItemID      string      `json:"item_id"`
	OfferID     string      `json:"offer_id"`
	Quantity    int         `json:"quantity"`
	UnitIndices []int       `json:"unit_indices"`
}

type OrderRequest struct {
	ReceiptByItem bool               `json:"receipt_by_item,omitempty"`
	ID            string             `json:"id"`
	Number        int64              `json:"number"`
	PurchaseID    string             `json:"purchase_id"`
	UserID        string             `json:"user_id"`
	Kind          string             `json:"kind"`
	Origin        string             `json:"origin"`
	Status        string             `json:"status"`
	Version       int                `json:"version"`
	Reason        string             `json:"reason"`
	CreatedAt     time.Time          `json:"created_at"`
	CreatedBy     string             `json:"created_by"`
	ReviewedAt    *time.Time         `json:"reviewed_at,omitempty"`
	ReviewedBy    string             `json:"reviewed_by,omitempty"`
	ReviewReason  string             `json:"review_reason,omitempty"`
	GoodsReceived bool               `json:"goods_received"`
	ReceivedAt    *time.Time         `json:"received_at,omitempty"`
	Inspected     bool               `json:"inspected"`
	Healthy       bool               `json:"healthy"`
	InspectedAt   *time.Time         `json:"inspected_at,omitempty"`
	StockApplied  bool               `json:"stock_applied"`
	Items         []OrderRequestItem `json:"items"`
}
