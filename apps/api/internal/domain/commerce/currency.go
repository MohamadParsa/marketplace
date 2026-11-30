package commerce

import "errors"

type Currency string

const (
	CurrencyToman Currency = "IRT"
	CurrencyRial  Currency = "IRR"
	SiteCurrency           = CurrencyToman
	RialPerToman           = 10
)

func (c Currency) Valid() bool { return c == CurrencyToman || c == CurrencyRial }

var ErrGatewayConversion = errors.New("invalid_gateway_conversion")

// GatewayAmount prepares an integer provider amount. Amount storage is rial;
// the fixed ratio never comes from gateway settings. Fractional toman fail
// instead of silently changing the amount owed by a customer. The future
// adapter must snapshot the result and currency per attempt.
func GatewayAmount(amount Amount, currency Currency) (int64, error) {
	if amount <= 0 || amount > MaxAmount || !currency.Valid() {
		return 0, ErrGatewayConversion
	}
	if currency == CurrencyToman {
		if amount%RialPerToman != 0 {
			return 0, ErrGatewayConversion
		}
		return int64(amount / RialPerToman), nil
	}
	return int64(amount), nil
}
