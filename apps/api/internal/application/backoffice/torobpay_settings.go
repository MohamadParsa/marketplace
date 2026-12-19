package backoffice

import (
	"context"
	"errors"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const (
	torobPayProvider   = "torobpay"
	torobPayBaseURL    = "https://cpg.torobpay.com"
	torobPaySimulation = "sandbox"
	torobPayMin        = 200_000
	torobPayMax        = 1_000_000_000
)

var torobPayCredentials = []string{"client_id", "client_secret", "username", "api_password"}

func torobPayDefinition() GatewayProvider {
	return GatewayProvider{ID: torobPayProvider, Name: "ترب‌پی", ExecutionReady: true,
		Sections: []GatewaySection{{ID: "payment", Label: "اتصال به ترب‌پی", Expanded: true,
			Description: "پرداخت چهارقسطه برای مشتری، با قیمت روش فروش نقدی چریوا. اطلاعات اتصال حساب پذیرنده را از پنل ترب‌پی بردارید."}},
		Fields: []GatewayField{
			{Key: "client_id", Label: "کد پذیرنده (Client ID)", Kind: "credential", Section: "payment", MaxLength: 160, RequiredForActivation: true},
			{Key: "client_secret", Label: "کلید پذیرنده (Client Secret)", Kind: "secret", Section: "payment", MaxLength: 512, RequiredForActivation: true},
			{Key: "username", Label: "نام کاربری API", Kind: "credential", Section: "payment", MaxLength: 254, RequiredForActivation: true},
			{Key: "api_password", Label: "رمز عبور API", Kind: "secret", Section: "payment", MaxLength: 512, RequiredForActivation: true},
			{Key: "environment", Label: "محیط پرداخت", Kind: "select", Section: "payment", Default: "production",
				Options: []GatewayOption{{"production", "واقعی"}, {gatewayLocalLive, "پرداخت واقعی از لوکال"}, {torobPaySimulation, "شبیه‌ساز محلی"}}},
			{Key: "base_url", Label: "آدرس پایهٔ رسمی ترب‌پی", Kind: "url", Section: "payment", Default: torobPayBaseURL, ReadOnly: true},
			{Key: "currency", Label: "واحد مبلغ ارسالی", Kind: "select", Section: "payment", Default: string(commerce.CurrencyRial),
				ReadOnly: true, Options: []GatewayOption{{string(commerce.CurrencyRial), "ریال (IRR)"}}},
			{Key: "payment_type", Label: "نوع پرداخت API", Kind: "select", Section: "payment", Default: "ONLINE_CREDIT",
				Options: []GatewayOption{{"ONLINE_CREDIT", "خرید اعتباری طبق راهنما"}, {"INSTALLMENT", "اقساطی در صورت تأیید پذیرنده"}}},
		},
	}
}

func (s *Service) torobPayDefaults() commerce.GatewaySettings {
	provider := torobPayDefinition()
	values, _ := validateGatewayValues(provider, GatewaySettingsInput{})
	if s.digipaySimulationAllowed() {
		values["environment"] = torobPaySimulation
	}
	return commerce.GatewaySettings{Provider: provider.ID, Name: provider.Name, AllCategories: true,
		Values: values, Min: torobPayMin, Max: torobPayMax, MaxAutomaticRetries: 1}
}

func validateTorobPayValues(values, fields map[string]string) (map[string]string, map[string]string) {
	switch values["environment"] {
	case "production", gatewayLocalLive, torobPaySimulation:
	default:
		fields["values.environment"] = "محیط ترب‌پی معتبر نیست."
	}
	if strings.TrimRight(values["base_url"], "/") != torobPayBaseURL {
		fields["values.base_url"] = "آدرس رسمی API ترب‌پی معتبر نیست."
	}
	values["base_url"] = torobPayBaseURL
	if values["currency"] != string(commerce.CurrencyRial) {
		fields["values.currency"] = "ترب‌پی مبلغ را به ریال دریافت می‌کند."
	}
	if v := values["payment_type"]; v != "ONLINE_CREDIT" && v != "INSTALLMENT" {
		fields["values.payment_type"] = "نوع پرداخت ترب‌پی معتبر نیست."
	}
	return values, fields
}

func torobPayCredentialsReady(credentials map[string]string) bool {
	for _, name := range torobPayCredentials {
		if strings.TrimSpace(credentials[name]) == "" {
			return false
		}
	}
	return !strings.Contains(credentials["client_id"], ":")
}

// PrepareTorobPay seeds a single default setup and preserves subsequent edits.
func (s *Service) PrepareTorobPay(ctx context.Context, localSimulation bool, credentials map[string]string) error {
	useCredentials := !s.gatewayLocalCallback && torobPayCredentialsReady(credentials) && s.gatewayCipher != nil
	if repo, ok := s.repository.(interface {
		GatewaySettingsSaved(context.Context, string) (bool, error)
	}); ok {
		saved, err := repo.GatewaySettingsSaved(ctx, torobPayProvider)
		if err != nil || saved {
			return err
		}
	}
	alreadySaved := errors.New("torobpay settings already saved")
	err := s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		if _, saved := configuredGateway(*w, torobPayProvider); saved {
			return alreadySaved
		}
		g := s.torobPayDefaults()
		g.ID, g.Version = "default-torobpay", 1
		g.Active = localSimulation && g.Values["environment"] == torobPaySimulation && s.digipaySimulationAllowed()
		if useCredentials {
			provider := torobPayDefinition()
			checked, fields := validateGatewayCredentials(provider, GatewaySettingsInput{Credentials: credentials})
			if len(fields) == 0 {
				if err := s.sealGatewayCredentials(&g, checked); err != nil {
					return err
				}
			}
		}
		c := commerceState(w)
		c.GatewaySettings = append(c.GatewaySettings, g)
		return nil
	})
	if errors.Is(err, alreadySaved) {
		return nil
	}
	return err
}
