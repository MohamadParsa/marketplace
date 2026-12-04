package backoffice

import (
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const gatewayMethodKind = "online-gateway"

func gatewayPaymentMethods(w Workspace) []commerce.PaymentMethod {
	if w.Commerce == nil {
		return nil
	}
	var methods []commerce.PaymentMethod
	for _, g := range w.Commerce.GatewaySettings {
		if gatewayAdapters[g.Provider] == nil {
			continue
		}
		minimum, maximum := g.Min, g.Max
		if g.Provider == "zibal" {
			minimum = max(minimum, 1000)
			if maximum == 0 {
				maximum = 4_000_000_000
			} else {
				maximum = min(maximum, 4_000_000_000)
			}
		}
		methods = append(methods, commerce.PaymentMethod{
			ID: "gateway:" + g.Provider, Name: g.Name, GatewayProvider: g.Provider, Kind: gatewayMethodKind,
			Active: g.Active, Min: minimum, Max: maximum, AllCategories: g.AllCategories,
			AllowedCategories: g.AllowedCategories, ExcludedCategories: g.ExcludedCategories, Instructions: g.Instructions,
			LogoID: g.LogoID, ShippingMethodIDs: g.ShippingMethodIDs,
		})
	}
	return methods
}

func checkoutPaymentMethods(w Workspace) []commerce.PaymentMethod {
	return append(slices.Clone(commerceState(&w).Settings.Methods), gatewayPaymentMethods(w)...)
}

func configuredGateway(w Workspace, provider string) (commerce.GatewaySettings, bool) {
	if w.Commerce != nil {
		for _, g := range w.Commerce.GatewaySettings {
			if g.Provider == provider {
				return g, true
			}
		}
	}
	return commerce.GatewaySettings{}, false
}

func (s *Service) paymentConnection(g commerce.GatewaySettings) (gatewayConnection, error) {
	def, ok := gatewayProviderDefinition(g.Provider)
	if !ok || gatewayAdapters[g.Provider] == nil {
		return gatewayConnection{}, ErrInvalidMethod
	}
	values, errors := validateGatewayValues(def, GatewaySettingsInput{Values: g.Values})
	if len(errors) != 0 {
		return gatewayConnection{}, ErrInvalidMethod
	}
	c := gatewayConnection{Provider: g.Provider, Environment: values["environment"], BaseURL: values["base_url"],
		Currency: commerce.Currency(values["currency"]), AutoVerify: values["auto_verify"] == "true", VerifyRetries: g.MaxAutomaticRetries}
	if c.Environment == "sandbox" && !s.gatewayLocalCallback {
		return c, ErrInvalidMethod
	}
	if c.Provider == "zibal" && c.Environment == "sandbox" {
		c.Merchant = "zibal"
		return c, nil
	}
	credentials, err := s.readGatewayCredentials(g)
	if err != nil {
		return c, err
	}
	c.Merchant = credentials["merchant_id"]
	if c.Merchant == "" || (c.Environment == "production" && strings.EqualFold(c.Merchant, "zibal")) {
		return c, ErrInvalidMethod
	}
	return c, nil
}

func (s *Service) gatewayAvailable(w Workspace, provider string) bool {
	g, ok := configuredGateway(w, provider)
	if !ok || !g.Active {
		return false
	}
	callback, err := s.GatewayCallbackURL(provider)
	if err != nil {
		return false
	}
	c, err := s.paymentConnection(g)
	return err == nil && (c.Environment != "production" || strings.HasPrefix(callback, "https://"))
}
