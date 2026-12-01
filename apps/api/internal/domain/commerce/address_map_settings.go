package commerce

// Nil credentials inherit their environment defaults. An empty value is an
// explicit removal; non-empty values are encrypted independently.
type AddressMapSettings struct {
	Version    int     `json:"version"`
	Enabled    bool    `json:"enabled"`
	DailyLimit int     `json:"daily_limit"`
	WebKey     *string `json:"web_key,omitempty"`
	ServiceKey *string `json:"service_key,omitempty"`
}
