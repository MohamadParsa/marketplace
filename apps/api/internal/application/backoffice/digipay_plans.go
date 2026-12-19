package backoffice

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const digipayProvider = "digipay"
const digipaySimulation = "local-simulation"
const digipayOfficialBase = "https://api.mydigipay.com/digipay/api"

type digipayPlan struct {
	ID, Name     string
	PurchaseType int
}

var digipayPlans = []digipayPlan{
	{"bnpl_1", "تک‌قسط دیجی‌پی", 13},
	{"bnpl_4", "۴ قسط دیجی‌پی", 13},
	{"bnpl_6", "۶ قسط دیجی‌پی", 13},
	{"loan", "وام دیجی‌پی", 5},
}

func lookupDigipayPlan(key string) (digipayPlan, bool) {
	for _, p := range digipayPlans {
		if p.ID == key {
			return p, true
		}
	}
	return digipayPlan{}, false
}

func digipayProviderDefinition() GatewayProvider {
	fields := []GatewayField{
		{Key: "environment", Label: "محیط پرداخت", Kind: "select", Section: "payment", Default: digipaySimulation, Options: []GatewayOption{{digipaySimulation, "شبیه‌ساز محلی چریوا"}, {gatewayLocalLive, "پرداخت واقعی از لوکال (وام)"}, {"production", "پیش‌نویس اتصال واقعی (غیرفعال)"}}},
		{Key: "base_url", Label: "آدرس پایه رسمی", Kind: "url", Section: "payment", Default: digipayOfficialBase, ReadOnly: true},
		{Key: "currency", Label: "واحد مبلغ", Kind: "select", Section: "payment", Default: string(commerce.CurrencyRial), ReadOnly: true, Options: []GatewayOption{{string(commerce.CurrencyRial), "ریال (IRR)"}}},
		{Key: "product_type", Label: "نوع کالاهای سبد آزمون واقعی", Kind: "select", Section: "payment", Default: "1", Options: []GatewayOption{{"1", "بادوام"}, {"2", "مصرفی"}, {"3", "خدمات"}, {"4", "مصرفی بادوام"}}},
		{Key: "client_id", Label: "شناسه کلاینت API", Kind: "credential", Section: "api", MaxLength: 254},
		{Key: "client_secret", Label: "کلید محرمانه کلاینت API", Kind: "secret", Section: "api", MaxLength: 4096},
		{Key: "username", Label: "نام کاربری API پذیرنده", Kind: "credential", Section: "api", MaxLength: 254, Helper: "نام کاربری معرفی‌شده برای سرویس توکن دیجی‌پی."},
		{Key: "api_password", Label: "رمز عبور API پذیرنده", Kind: "secret", Section: "api", MaxLength: 4096, Helper: "رمز صادرشده برای سرویس OAuth پذیرنده. این فیلد جدا از کلید کلاینت است."},
	}
	for _, p := range digipayPlans {
		fields = append(fields, GatewayField{Key: "plan_" + p.ID, Label: p.Name, Kind: "select", Section: "plans", Default: "false", Options: []GatewayOption{{"false", "خاموش"}, {"true", "فعال"}}})
	}
	return GatewayProvider{ID: digipayProvider, Name: "دیجی‌پی", Fields: fields, Sections: []GatewaySection{
		{ID: "plans", Label: "طرح‌های پرداخت دیجی‌پی", Expanded: false, Description: "هر طرح را جدا فعال کنید. در صفحهٔ روش‌های فروش، طرح را به روش اعتباری یا اقساطی وصل کنید و نرخ مارکاپ را همان‌جا تنظیم کنید."},
		{ID: "payment", Label: "محیط پرداخت", Description: "در حالت واقعی لوکال، فقط طرح وام قابل تأیید است. در صفحهٔ دیجی‌پی هم وام را انتخاب کنید. نوع کالا باید با سبد آزمون یکسان باشد."},
		{ID: "api", Label: "اعتبارنامهٔ API دیجی‌پی", Description: "برای اتصال واقعی هر چهار فیلد لازم‌اند. بعد از ذخیره، از کارت دیجی‌پی «تست اتصال API» را بزنید. شبیه‌ساز به این اطلاعات نیاز ندارد."},
	}}
}

func validateDigipayValues(values, fields map[string]string) (map[string]string, map[string]string) {
	if mode := values["environment"]; mode != digipaySimulation && mode != "production" && mode != gatewayLocalLive {
		fields["values.environment"] = "محیط دیجی‌پی معتبر نیست."
	}
	if values["currency"] != string(commerce.CurrencyRial) {
		fields["values.currency"] = "دیجی‌پی مبلغ را به ریال می‌گیرد."
	}
	if values["base_url"] != digipayOfficialBase {
		fields["values.base_url"] = "فقط آدرس رسمی دیجی‌پی پذیرفته می‌شود."
	}
	if n, err := strconv.Atoi(values["product_type"]); err != nil || n < 1 || n > 4 {
		fields["values.product_type"] = "نوع کالای آزمون باید از ۱ تا ۴ باشد."
	}
	for _, p := range digipayPlans {
		key := "plan_" + p.ID
		if values[key] != "true" && values[key] != "false" {
			fields["values."+key] = "وضعیت طرح معتبر نیست."
		}
	}
	return values, fields
}

func digipayCheckoutMethods(g commerce.GatewaySettings) []commerce.PaymentMethod {
	methods := make([]commerce.PaymentMethod, 0, len(digipayPlans))
	for _, p := range digipayPlans {
		methods = append(methods, commerce.PaymentMethod{
			ID: "gateway:" + digipayProvider + ":" + p.ID, Name: p.Name, GatewayProvider: digipayProvider, GatewayPlan: p.ID, GatewaySimulation: g.Values["environment"] == digipaySimulation, GatewayLocalLive: g.Values["environment"] == gatewayLocalLive, Kind: gatewayMethodKind,
			Active: g.Active && g.Values["plan_"+p.ID] == "true" && (g.Values["environment"] == digipaySimulation || g.Values["environment"] == gatewayLocalLive && p.ID == "loan"),
			Min:    g.Min, Max: g.Max, AllCategories: g.AllCategories, AllowedCategories: g.AllowedCategories, ExcludedCategories: g.ExcludedCategories,
			LogoID: g.LogoID, Instructions: g.Instructions, ShippingMethodIDs: g.ShippingMethodIDs,
		})
	}
	return methods
}

func (s *Service) digipaySimulationAllowed() bool {
	if !s.gatewayLocalCallback {
		return false
	}
	base, err := url.Parse(s.gatewayPublicBaseURL)
	return err == nil && (base.Scheme == "http" || base.Scheme == "https") && gatewayLoopbackHost(base.Hostname())
}

func (s *Service) gatewayMethodAvailable(w Workspace, m commerce.PaymentMethod) bool {
	if !s.gatewayAvailable(w, m.GatewayProvider) {
		return false
	}
	g, _ := configuredGateway(w, m.GatewayProvider)
	if m.GatewayLocalLive != (g.Values["environment"] == gatewayLocalLive) {
		return false
	}
	if m.GatewayProvider == torobPayProvider {
		return m.GatewaySimulation == (g.Values["environment"] == torobPaySimulation)
	}
	if m.GatewayProvider != digipayProvider {
		return true
	}
	return slices.ContainsFunc(gatewayPaymentMethods(w), func(current commerce.PaymentMethod) bool {
		return current.ID == m.ID && current.GatewayPlan == m.GatewayPlan && current.GatewaySimulation == m.GatewaySimulation && current.Active
	})
}

func digipayPlanType(p digipayPlan) string { return strconv.Itoa(p.PurchaseType) }
