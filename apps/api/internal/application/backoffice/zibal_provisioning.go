package backoffice

import (
	"context"
	"errors"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

// PrepareProductionZibal provisions live settings without activating payments.
// A configured live merchant is owned by backoffice and survives later releases.
func (s *Service) PrepareProductionZibal(ctx context.Context, merchant string) error {
	merchant = strings.TrimSpace(merchant)
	if s.gatewayLocalCallback || !zibalMerchant.MatchString(merchant) || strings.EqualFold(merchant, "zibal") {
		return errors.New("Zibal provisioning requires a valid live merchant code")
	}
	if callback, err := s.GatewayCallbackURL("zibal"); err != nil || !strings.HasPrefix(callback, "https://") || s.gatewayCipher == nil {
		return errors.New("Zibal provisioning requires the HTTPS callback origin and payment encryption key")
	}
	provider, _ := gatewayProviderDefinition("zibal")
	values, _ := validateGatewayValues(provider, GatewaySettingsInput{Values: map[string]string{"environment": "production"}})
	unchanged := errors.New("live Zibal merchant already configured")
	err := s.repository.Update(ctx, func(w *Workspace) error {
		c := commerceState(w)
		for i := range c.GatewaySettings {
			g := &c.GatewaySettings[i]
			if g.Provider != "zibal" {
				continue
			}
			credentials, err := s.readGatewayCredentials(*g)
			if err != nil {
				return err
			}
			if g.Values["environment"] == "production" && credentials["merchant_id"] != "" && !strings.EqualFold(credentials["merchant_id"], "zibal") {
				return unchanged
			}
			credentials["merchant_id"] = merchant
			if err = s.sealGatewayCredentials(g, credentials); err != nil {
				return err
			}
			g.Values = values
			g.Active = false
			g.Version++
			return nil
		}
		g := commerce.GatewaySettings{ID: "production-zibal", Provider: provider.ID, Name: provider.Name, Version: 1, AllCategories: true, Values: values}
		if err := s.sealGatewayCredentials(&g, map[string]string{"merchant_id": merchant}); err != nil {
			return err
		}
		c.GatewaySettings = append(c.GatewaySettings, g)
		return nil
	})
	if errors.Is(err, unchanged) {
		return nil
	}
	return err
}
