package commerce

type TorobFeedSettings struct {
	Version   int    `json:"version"`
	PublicKey string `json:"public_key"`
}

type Integrations struct {
	TorobFeed         *TorobFeedSettings                 `json:"torob_feed,omitempty"`
	Version           int                                `json:"version"`
	Bale              BaleSettings                       `json:"bale"`
	BaleGroups        []BaleGroup                        `json:"bale_groups"`
	SMS               *SMSSettings                       `json:"sms,omitempty"`
	OrderSMSTemplates *OrderSMSTemplates                 `json:"order_sms_templates,omitempty"`
	BaleSafir         *BaleSafirSettings                 `json:"bale_safir,omitempty"`
	StoreOrderAlerts  map[string]StoreOrderAlertSettings `json:"store_order_alerts,omitempty"`
}
type BaleSafirSettings struct {
	Version         int    `json:"version"`
	BotID           int64  `json:"bot_id"`
	EncryptedAPIKey string `json:"encrypted_api_key"`
}

const (
	OrderAlertSMS  = "sms"
	OrderAlertBale = "bale-safir"
)

type StoreOrderAlertRecipient struct {
	UserID  string `json:"user_id"`
	Channel string `json:"channel"`
}

// A saved policy with no recipients turns off store order alerts.
type StoreOrderAlertSettings struct {
	Version    int                        `json:"version"`
	Recipients []StoreOrderAlertRecipient `json:"recipients"`
}
type OrderSMSTemplates struct {
	Version  int                        `json:"version"`
	Texts    map[string]string          `json:"texts,omitempty"`
	Bindings map[string]OrderSMSBinding `json:"bindings,omitempty"`
}
type OrderSMSBinding struct {
	TemplateID int32               `json:"template_id"`
	Parameters []OrderSMSParameter `json:"parameters"`
}
type OrderSMSParameter struct {
	Name  string `json:"name"`
	Field string `json:"field"`
}
type SMSSettings struct {
	Version         int    `json:"version"`
	EncryptedAPIKey string `json:"encrypted_api_key"`
	TemplateID      int32  `json:"template_id"`
	OTPParameter    string `json:"otp_parameter"`
}
type BaleGroup struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	ChatID  string   `json:"chat_id"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
}

type BaleSettings struct {
	Enabled        bool     `json:"enabled"`
	ChatID         string   `json:"chat_id"`
	BackofficeURL  string   `json:"backoffice_url"`
	Events         []string `json:"events"`
	EncryptedToken string   `json:"encrypted_token,omitempty"`
}
