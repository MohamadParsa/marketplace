package commerce

type Integrations struct {
	Version           int                `json:"version"`
	Bale              BaleSettings       `json:"bale"`
	BaleGroups        []BaleGroup        `json:"bale_groups"`
	SMS               *SMSSettings       `json:"sms,omitempty"`
	OrderSMSTemplates *OrderSMSTemplates `json:"order_sms_templates,omitempty"`
}
type OrderSMSTemplates struct {
	Version int               `json:"version"`
	Texts   map[string]string `json:"texts,omitempty"`
}
type SMSSettings struct {
	Version           int    `json:"version"`
	EncryptedAPIKey   string `json:"encrypted_api_key"`
	TemplateID        int32  `json:"template_id"`
	OTPParameter      string `json:"otp_parameter"`
	TransactionalLine int64  `json:"transactional_line"`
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
