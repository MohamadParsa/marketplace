package commerce

import "time"

type PaymentRefundKey struct{ ID, PurchaseID string }

// PaymentRefund reserves a plan before a provider is contacted. Only its
// completed OrderRefund contributes to seller settlements and revenue reports.
type PaymentRefund struct {
	ID              string             `json:"id"`
	PurchaseID      string             `json:"purchase_id"`
	ActorID         string             `json:"actor_id"`
	Reason          string             `json:"reason"`
	Method          string             `json:"method"`
	Status          string             `json:"status"`
	ProviderAction  string             `json:"provider_action,omitempty"`
	ProviderTarget  int64              `json:"provider_target,omitempty"`
	AttemptID       string             `json:"attempt_id,omitempty"`
	Provider        string             `json:"provider,omitempty"`
	ProviderName    string             `json:"provider_name,omitempty"`
	ProviderRef     string             `json:"provider_ref,omitempty"`
	OnlineAmount    Amount             `json:"online_amount,omitempty"`
	GatewayToWallet Amount             `json:"gateway_to_wallet,omitempty"`
	GatewayCounted  Amount             `json:"gateway_counted,omitempty"`
	WalletSources   []CreditAllocation `json:"wallet_sources,omitempty"`
	WalletPrincipal Amount             `json:"wallet_principal,omitempty"`
	Withdrawable    bool               `json:"withdrawable,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	Result          OrderRefund        `json:"result"`
}
