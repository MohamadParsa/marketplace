package commerce

// StorePaymentPolicy combines marketplace permission and seller opt-outs.
// A missing policy inherits the website's active payment methods.
type StorePaymentPolicy struct {
	Version         int                 `json:"version"`
	SelectedOnly    bool                `json:"selected_only,omitempty"`
	AllowedIDs      []string            `json:"allowed_ids,omitempty"`
	DisabledIDs     []string            `json:"disabled_ids,omitempty"`
	GatewayProducts map[string][]string `json:"gateway_products,omitempty"`
}
