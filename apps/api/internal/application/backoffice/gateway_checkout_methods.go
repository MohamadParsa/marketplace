package backoffice

import (
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const gatewayMethodKind = "online-gateway"
const gatewayLocalLive = "local-live"

func gatewayPaymentMethods(w Workspace) []commerce.PaymentMethod {
	if w.Commerce == nil {
		return nil
	}
	var methods []commerce.PaymentMethod
	for _, g := range w.Commerce.GatewaySettings {
		if gatewayAdapters[g.Provider] == nil {
			continue
		}
		if g.Provider == digipayProvider {
			methods = append(methods, digipayCheckoutMethods(g)...)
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
		if g.Provider == carbonProvider {
			minimum = max(minimum, 1)
			if maximum == 0 || maximum > carbonMaxAmount {
				maximum = carbonMaxAmount
			}
		}
		if g.Provider == torobPayProvider {
			minimum = max(minimum, torobPayMin)
			if maximum == 0 {
				maximum = torobPayMax
			} else {
				maximum = min(maximum, torobPayMax)
			}
		}
		methods = append(methods, commerce.PaymentMethod{
			ID: "gateway:" + g.Provider, Name: g.Name, GatewayProvider: g.Provider, Kind: gatewayMethodKind,
			Active: g.Active, Min: minimum, Max: maximum, AllCategories: g.AllCategories, GatewayLocalLive: g.Values["environment"] == gatewayLocalLive,
			AllowedCategories: g.AllowedCategories, ExcludedCategories: g.ExcludedCategories, Instructions: g.Instructions,
			LogoID: g.LogoID, ShippingMethodIDs: g.ShippingMethodIDs,
			GatewaySimulation: g.Provider == torobPayProvider && g.Values["environment"] == torobPaySimulation,
		})
	}
	return methods
}

func checkoutPaymentMethods(w Workspace) []commerce.PaymentMethod {
	methods := append(slices.Clone(commerceState(&w).Settings.Methods), gatewayPaymentMethods(w)...)
	return slices.DeleteFunc(methods, func(method commerce.PaymentMethod) bool {
		return method.Kind == gatewayMethodKind && gatewayAdapters[method.GatewayProvider] == nil ||
			!allowsVitrineMethod(w.commerceVitrine.PaymentMethodIDs, method.ID)
	})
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
		Currency: commerce.Currency(values["currency"]), VerifyRetries: g.MaxAutomaticRetries}
	if (c.Environment == "sandbox" || c.Environment == gatewayLocalLive) && !s.gatewayLocalCallback {
		return c, ErrInvalidMethod
	}
	if c.Provider == digipayProvider {
		if c.Environment == digipaySimulation && s.digipaySimulationAllowed() {
			return c, nil
		}
		if c.Environment != gatewayLocalLive {
			return c, ErrInvalidMethod
		}
		credentials, err := s.readGatewayCredentials(g)
		if err != nil {
			return c, err
		}
		if !digipayCredentialsReady(credentials) {
			return c, ErrInvalidMethod
		}
		c.DigipayCredentials = credentials
		return c, nil
	}
	if c.Provider == "zibal" && c.Environment == "sandbox" {
		c.Merchant = "zibal"
		return c, nil
	}
	if c.Provider == torobPayProvider && c.Environment == torobPaySimulation {
		if !s.digipaySimulationAllowed() {
			return c, ErrInvalidMethod
		}
		return c, nil
	}
	credentials, err := s.readGatewayCredentials(g)
	if err != nil {
		return c, err
	}
	if c.Provider == torobPayProvider {
		callback, err := s.GatewayCallbackURL(torobPayProvider)
		if err != nil || !strings.HasPrefix(callback, "https://") || !torobPayCredentialsReady(credentials) {
			return c, ErrInvalidMethod
		}
		c.TorobCredentials, c.TorobPaymentType = credentials, values["payment_type"]
		return c, nil
	}
	if c.Provider == carbonProvider {
		c.CarbonRedirectHost = values["redirect_host"]
		c.VerifyRetries = 0
		if c.CarbonRedirectHost == "" {
			return c, ErrInvalidMethod
		}
	}
	c.Merchant = credentials["merchant_id"]
	if c.Merchant == "" || ((c.Environment == "production" || c.Environment == gatewayLocalLive) && strings.EqualFold(c.Merchant, "zibal")) {
		return c, ErrInvalidMethod
	}
	return c, nil
}

// The provider still applies its own callback and browser Referer policy.
func (s *Service) gatewayLocalLiveCallbackReady(provider string) bool {
	_, err := s.GatewayCallbackURL(provider)
	return s.gatewayLocalCallback && err == nil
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
	return err == nil && (c.Environment != "production" || strings.HasPrefix(callback, "https://")) &&
		(c.Environment != gatewayLocalLive || s.gatewayLocalLiveCallbackReady(provider))
}
