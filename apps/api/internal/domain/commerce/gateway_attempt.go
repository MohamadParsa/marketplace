package commerce

import "time"

type GatewayAttempt struct {
	ReturnVitrineID         string              `json:"return_vitrine_id,omitempty"`
	WalletOwner             string              `json:"wallet_owner,omitempty"`
	Provider                string              `json:"provider"`
	Plan                    string              `json:"plan,omitempty"`
	TrackingCode            string              `json:"tracking_code,omitempty"`
	ProviderRedirect        string              `json:"provider_redirect,omitempty"`
	DigipayPhone            string              `json:"-"`
	DigipayItems            []GatewayBasketItem `json:"-"`
	TorobOrder              map[string]any      `json:"-"`
	TorobCanSettle          bool                `json:"-"`
	CarbonInvoice           map[string]any      `json:"-"`
	CarbonCallbackSucceeded bool                `json:"carbon_callback_succeeded,omitempty"`
	CarbonCallbackReturned  bool                `json:"carbon_callback_returned,omitempty"`
	SimulationResult        string              `json:"simulation_result,omitempty"`
	RequestToken            string              `json:"request_token"`
	ResponseToken           string              `json:"response_token,omitempty"`
	ClosedReason            string              `json:"closed_reason,omitempty"`
	Reference               string              `json:"reference,omitempty"`
	CallbackURL             string              `json:"callback_url"`
	Description             string              `json:"description"`
	ProviderAmount          int64               `json:"provider_amount"`
	Markup                  Amount              `json:"markup,omitempty"`
	Connection              GatewaySettings     `json:"connection"`
	Calls                   []GatewayCall       `json:"calls,omitempty"`
	StartedAt               *time.Time          `json:"started_at,omitempty"`
	RequestFinished         bool                `json:"request_finished,omitempty"`
	VerifyStartedAt         *time.Time          `json:"verify_started_at,omitempty"`
	VerifiedAt              *time.Time          `json:"verified_at,omitempty"`
}

type GatewayBasketItem struct {
	ProcessCode string `json:"productCode"`
	Brand       string `json:"brand"`
	ProductType int    `json:"productType"`
	Count       int    `json:"count"`
}

type GatewayCall struct {
	At              time.Time    `json:"at"`
	Stage           string       `json:"stage"`
	Curl            string       `json:"curl"`
	Response        string       `json:"response,omitempty"`
	HTTPStatus      int          `json:"http_status,omitempty"`
	Message         string       `json:"message,omitempty"`
	CustomerMessage string       `json:"customer_message,omitempty"`
	Followup        *GatewayCall `json:"-"`
}
