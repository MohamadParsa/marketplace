package commerce

import "time"

type GatewayAttempt struct {
	WalletOwner     string          `json:"wallet_owner,omitempty"`
	Provider        string          `json:"provider"`
	RequestToken    string          `json:"request_token"`
	ResponseToken   string          `json:"response_token,omitempty"`
	ClosedReason    string          `json:"closed_reason,omitempty"`
	Reference       string          `json:"reference,omitempty"`
	CallbackURL     string          `json:"callback_url"`
	Description     string          `json:"description"`
	ProviderAmount  int64           `json:"provider_amount"`
	Connection      GatewaySettings `json:"connection"`
	Calls           []GatewayCall   `json:"calls,omitempty"`
	StartedAt       *time.Time      `json:"started_at,omitempty"`
	RequestFinished bool            `json:"request_finished,omitempty"`
	VerifyStartedAt *time.Time      `json:"verify_started_at,omitempty"`
	VerifiedAt      *time.Time      `json:"verified_at,omitempty"`
}

type GatewayCall struct {
	At         time.Time    `json:"at"`
	Stage      string       `json:"stage"`
	Curl       string       `json:"curl"`
	Response   string       `json:"response,omitempty"`
	HTTPStatus int          `json:"http_status,omitempty"`
	Message    string       `json:"message,omitempty"`
	Followup   *GatewayCall `json:"-"`
}
