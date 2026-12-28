package backoffice

import "github.com/cherriva/marketplace/apps/api/internal/domain/commerce"

func gatewayQuoteMarkup(g commerce.GatewaySettings, principal commerce.Amount) (commerce.Amount, error) {
	if principal == 0 || g.MarkupBPS == 0 {
		return 0, nil
	}
	currency := commerce.Currency(g.Values["currency"])
	if currency == "" {
		currency = commerce.CurrencyRial
	}
	units, err := commerce.GatewayAmount(principal, currency)
	if err != nil {
		return 0, ErrInvalidMethod
	}
	markup, err := commerce.Percent(commerce.Amount(units), g.MarkupBPS)
	if err != nil {
		return 0, ErrInvalidMethod
	}
	if currency == commerce.CurrencyToman {
		markup *= commerce.RialPerToman
	}
	if _, err := gatewayChargedAmount(g.Provider, currency, principal, markup); err != nil {
		return 0, err
	}
	return markup, nil
}

func gatewayChargedAmount(provider string, currency commerce.Currency, principal, markup commerce.Amount) (int64, error) {
	amount, err := commerce.Add(principal, markup)
	if err != nil {
		return 0, ErrInvalidMethod
	}
	sent, err := commerce.GatewayAmount(amount, currency)
	if err != nil {
		return 0, ErrInvalidMethod
	}
	switch provider {
	case "zibal":
		if sent < 1_000 || sent > 4_000_000_000 {
			return 0, ErrInvalidMethod
		}
	case carbonProvider:
		if sent > carbonMaxAmount {
			return 0, ErrInvalidMethod
		}
	case torobPayProvider:
		if sent > torobPayMax {
			return 0, ErrInvalidMethod
		}
	}
	return sent, nil
}
