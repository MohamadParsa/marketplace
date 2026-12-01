package commerce

type Integrations struct {
	Version int          `json:"version"`
	Bale    BaleSettings `json:"bale"`
}
type BaleSettings struct {
	Enabled        bool     `json:"enabled"`
	ChatID         string   `json:"chat_id"`
	BackofficeURL  string   `json:"backoffice_url"`
	Events         []string `json:"events"`
	EncryptedToken string   `json:"encrypted_token,omitempty"`
}
