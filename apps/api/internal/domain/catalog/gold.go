package catalog

// GoldOffer references an immutable profile version for a single offer.
// Weight is milligrams of net metal and fineness is parts per thousand.
type GoldOffer struct {
	ProfileID      string `json:"profile_id"`
	ProfileVersion int    `json:"profile_version"`
	WeightMG       int64  `json:"weight_mg,omitempty"`
	Fineness       int    `json:"fineness,omitempty"`
	Coin           string `json:"coin,omitempty"`
}

type GoldPricePart struct {
	Label  string `json:"label"`
	Basis  string `json:"basis"`
	Amount int64  `json:"amount_rial"`
}

type GoldPriceSnapshot struct {
	GoldOffer
	RateKey     string          `json:"rate_key"`
	RateVersion int             `json:"rate_version"`
	RateAmount  int64           `json:"rate_amount_rial"`
	BaseAmount  int64           `json:"base_rial"`
	Total       int64           `json:"total_rial"`
	Parts       []GoldPricePart `json:"parts"`
}
