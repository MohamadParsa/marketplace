package commerce

type Integrations struct {
	Version    int          `json:"version"`
	Bale       BaleSettings `json:"bale"`
	BaleGroups []BaleGroup  `json:"bale_groups"`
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
