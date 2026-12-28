package backoffice

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const carbonProvider = "carbon"
const carbonBaseURL = "https://api.carbon.ir/v1/cpg/payments"
const carbonMaxAmount = math.MaxInt32

var carbonHost = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)*carbon\.ir$`)

type carbonAdapter struct{}

func carbonDefinition() GatewayProvider {
	choices := []GatewayOption{{"false", "ارسال نشود"}, {"true", "ارسال شود"}}
	return GatewayProvider{
		ID: carbonProvider, Name: "کربن", ExecutionReady: true,
		Sections: []GatewaySection{{ID: "payment", Label: "اتصال به کربن", Expanded: true}, {ID: "payer", Label: "اطلاعات الزامی پرداخت‌کننده", Description: "فقط فیلدهایی را روشن کنید که کربن طبق قرارداد از پذیرنده می‌خواهد."}},
		Fields: []GatewayField{
			{Key: "merchant_id", Label: "کد پذیرنده کربن", Kind: "credential", Section: "payment", Format: "uuid", MaxLength: 36, RequiredForActivation: true},
			{Key: "environment", Label: "محیط پرداخت", Kind: "select", Section: "payment", Default: "production", ReadOnly: true, Options: []GatewayOption{{"production", "واقعی"}}},
			{Key: "base_url", Label: "آدرس رسمی API", Kind: "url", Section: "payment", Default: carbonBaseURL, ReadOnly: true},
			{Key: "currency", Label: "واحد مبلغ ارسالی", Kind: "select", Section: "payment", Default: string(commerce.CurrencyRial), ReadOnly: true, Options: []GatewayOption{{string(commerce.CurrencyRial), "ریال (IRR)"}}},
			{Key: "redirect_host", Label: "دامنه صفحه پرداخت کربن", Kind: "text", Section: "payment", MaxLength: 253, RequiredForActivation: true, Helper: "دامنهٔ دقیق اعلام‌شده توسط کربن، بدون https، مسیر یا پورت."},
			{Key: "send_payer_mobile", Label: "موبایل", Kind: "select", Section: "payer", Default: "false", Options: choices},
			{Key: "send_payer_name", Label: "نام و نام خانوادگی", Kind: "select", Section: "payer", Default: "false", Options: choices},
			{Key: "send_payer_national_code", Label: "کد ملی", Kind: "select", Section: "payer", Default: "false", Options: choices},
		},
	}
}

func validateCarbonValues(values, fields map[string]string) (map[string]string, map[string]string) {
	if values["environment"] != "production" || values["base_url"] != carbonBaseURL || values["currency"] != string(commerce.CurrencyRial) {
		fields["values.base_url"] = "کربن فقط با آدرس رسمی، محیط واقعی و مبلغ ریالی تنظیم می‌شود."
	}
	host := strings.ToLower(values["redirect_host"])
	if host != "" && (len(host) > 253 || !carbonHost.MatchString(host)) {
		fields["values.redirect_host"] = "دامنهٔ دقیق پرداخت زیر carbon.ir را وارد کنید."
	}
	values["redirect_host"] = host
	for _, key := range []string{"send_payer_mobile", "send_payer_name", "send_payer_national_code"} {
		if values[key] != "false" && values[key] != "true" {
			fields["values."+key] = "گزینهٔ ارسال را مشخص کنید."
		}
	}
	return values, fields
}

func carbonRedirect(raw, host string) string {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 8192 || host == "" || u.Scheme != "https" ||
		!strings.EqualFold(u.Host, host) || u.User != nil || u.Opaque != "" || u.Fragment != "" {
		return ""
	}
	return u.String()
}

type carbonItem struct {
	Reference     string `json:"reference"`
	Name          string `json:"name"`
	Quantity      int    `json:"quantity"`
	UnitPrice     string `json:"unit_price"`
	UnitDiscount  string `json:"unit_discount"`
	UnitTaxAmount string `json:"unit_tax_amount"`
}

func carbonPayer(w *Workspace, userID string, values map[string]string) (map[string]any, bool) {
	input := map[string]any{}
	mobile, name, national := values["send_payer_mobile"] == "true", values["send_payer_name"] == "true", values["send_payer_national_code"] == "true"
	if !mobile && !name && !national {
		return input, true
	}
	for _, user := range w.Users {
		if user.ID != userID {
			continue
		}
		if mobile {
			v := normalizeDigits(strings.TrimSpace(user.Phone))
			if !validPhone(v) {
				return nil, false
			}
			input["payer_mobile"] = v
		}
		if national {
			v := normalizeDigits(strings.TrimSpace(user.NationalID))
			if !identity.ValidNationalID(v) {
				return nil, false
			}
			input["payer_national_code"] = v
		}
		if name {
			first, last := strings.TrimSpace(user.FirstName), strings.TrimSpace(user.LastName)
			if first == "" || last == "" {
				parts := strings.Fields(user.Name)
				if len(parts) < 2 {
					return nil, false
				}
				first, last = parts[0], strings.Join(parts[1:], " ")
			}
			if !validCarbonName(first) || !validCarbonName(last) {
				return nil, false
			}
			input["payer_first_name"], input["payer_last_name"] = first, last
		}
		return input, true
	}
	return nil, false
}

func validCarbonName(value string) bool {
	letter := false
	for _, r := range value {
		if unicode.IsLetter(r) && unicode.In(r, unicode.Arabic) {
			letter = true
			continue
		}
		if unicode.IsSpace(r) || r == '\u200c' || (unicode.IsMark(r) && unicode.In(r, unicode.Arabic)) {
			continue
		}
		return false
	}
	return letter
}

func carbonInvoice(w *Workspace, q *commerce.Quote, p *commerce.Purchase, a *commerce.GatewayAttempt) (map[string]any, bool) {
	if q == nil || p == nil || q.GatewayMarkup != a.Markup || int64(q.Total+a.Markup) != a.ProviderAmount {
		return nil, false
	}
	invoice, ok := carbonPayer(w, p.UserID, a.Connection.Values)
	if !ok {
		return nil, false
	}
	discounts := map[string]commerce.Amount{}
	if q.Discount != nil {
		for _, discount := range q.Discount.Allocations {
			discounts[discount.Key] = discount.Amount
		}
	}
	var items []carbonItem
	var total commerce.Amount
	appendItem := func(reference, name string, qty int, price, discount commerce.Amount) {
		if len(items) > 0 {
			prev := &items[len(items)-1]
			if prev.Reference == reference && prev.UnitPrice == strconv.FormatInt(int64(price), 10) && prev.UnitDiscount == strconv.FormatInt(int64(discount), 10) {
				prev.Quantity += qty
				total += (price - discount) * commerce.Amount(qty)
				return
			}
		}
		items = append(items, carbonItem{reference, name, qty, strconv.FormatInt(int64(price), 10), strconv.FormatInt(int64(discount), 10), "0"})
		total += (price - discount) * commerce.Amount(qty)
	}
	for _, line := range q.Lines {
		list := line.UnitPrice
		if line.ReferenceUnitPrice != nil {
			list = max(list, *line.ReferenceUnitPrice)
		}
		for i := 0; i < line.Quantity; i++ {
			discount := list - line.UnitPrice + discounts[fmt.Sprintf("item:%s:%03d", line.OfferID, i)]
			if discount < 0 || discount > list {
				return nil, false
			}
			appendItem(line.ProductID, line.Name, 1, list, discount)
		}
	}
	for _, shipment := range q.Shipments {
		if fee := shipment.Method.Fee; fee > 0 {
			discount := discounts["shipping:"+shipment.StoreID]
			if discount < 0 || discount > fee {
				return nil, false
			}
			appendItem("shipping:"+shipment.StoreID, "هزینه ارسال", 1, fee, discount)
		}
	}
	if q.PackagingTotal > 0 {
		appendItem("packaging", "بسته‌بندی و عملیات", 1, q.PackagingTotal, 0)
	}
	if a.Markup > 0 {
		appendItem("gateway-markup", "هزینه پرداخت درگاه", 1, a.Markup, 0)
	}
	if len(items) == 0 || int64(total) != a.ProviderAmount {
		return nil, false
	}
	invoice["invoice_date"], invoice["items"] = p.CreatedAt.UTC().Format(time.RFC3339), items
	return invoice, true
}

type carbonReply struct {
	Type string `json:"type"`
	Data struct {
		Token       string `json:"token"`
		RedirectURL string `json:"redirect_url"`
		Amount      int64  `json:"invoice_amount"`
		Paid        *bool  `json:"is_paid"`
	} `json:"data"`
}

func carbonReplyDiagnostics(call *commerce.GatewayCall, code string) {
	messages := map[string]string{
		"ip_address_error":     "آدرس IP سرور در پنل کربن مجاز نیست.",
		"authorization_error":  "دسترسی پذیرنده به درگاه کربن برقرار نیست.",
		"merchant_code_error":  "کد پذیرنده در درگاه کربن تأیید نشد.",
		"validation_error":     "درگاه کربن اطلاعات فاکتور را نپذیرفت.",
		"payment_token_error":  "درگاه کربن شناسه پرداخت را نپذیرفت.",
		"invoice_amount_error": "مبلغ فاکتور با مبلغ ثبت‌شده در کربن مطابقت ندارد.",
		"server_error":         "سرویس کربن خطای داخلی گزارش کرد.",
	}
	if message, ok := messages[code]; ok {
		recordGatewayReply(call, map[string]any{"type": code}, code, "")
		call.CustomerMessage = message
	}
}

func (carbonAdapter) request(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	endpoint := carbonBaseURL
	if len(a.CarbonInvoice) == 0 {
		return "", gatewayCall("request", http.MethodPost, endpoint, nil), errGatewayResponse
	}
	input := a.CarbonInvoice
	input["merchant_code"], input["callback_url"], input["invoice_reference"], input["invoice_amount"], input["description"] = c.Merchant, a.CallbackURL, a.RequestToken, a.ProviderAmount, a.Description
	var reply carbonReply
	call, err := gatewayPostWithTrace(ctx, client, endpoint, input, &reply, gatewayCall("request", http.MethodPost, endpoint, nil))
	carbonReplyDiagnostics(&call, reply.Type)
	if call.HTTPStatus == http.StatusUnprocessableEntity && err == nil {
		return "", call, errGatewayDeclined
	}
	if err != nil || call.HTTPStatus != http.StatusCreated || strings.TrimSpace(reply.Data.Token) == "" || len(reply.Data.Token) > 2048 {
		return "", call, errGatewayPending
	}
	a.ProviderRedirect = carbonRedirect(reply.Data.RedirectURL, c.CarbonRedirectHost)
	if a.ProviderRedirect == "" {
		return "", call, errGatewayPending
	}
	return reply.Data.Token, call, nil
}

func (carbonAdapter) verify(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	endpoint := carbonBaseURL + "/verify"
	var reply carbonReply
	input := map[string]any{"merchant_code": c.Merchant, "token": a.ResponseToken, "invoice_reference": a.RequestToken, "invoice_amount": a.ProviderAmount}
	call, err := gatewayPostWithTrace(ctx, client, endpoint, input, &reply, gatewayCall("verify", http.MethodPost, endpoint, nil))
	carbonReplyDiagnostics(&call, reply.Type)
	if err != nil {
		return "", call, err
	}
	if call.HTTPStatus != http.StatusOK || reply.Data.Token != a.ResponseToken || reply.Data.Amount != a.ProviderAmount || reply.Data.Paid == nil {
		return "", call, errGatewayResponse
	}
	if !*reply.Data.Paid {
		return "", call, errGatewayPending
	}
	recordGatewayReply(&call, map[string]any{"invoice_amount": reply.Data.Amount, "is_paid": true}, "", "")
	// Carbon's verified response has no separate bank reference.
	return a.RequestToken, call, nil
}

func (carbonAdapter) redirect(gatewayConnection, string) string { return "" }

func finishCarbonPayment(w *Workspace, a *commerce.PaymentAttempt, reference string, now time.Time) error {
	c := commerceState(w)
	p := findPurchase(c, a.PurchaseID)
	if p == nil {
		return ErrNotFound
	}
	g := a.Gateway
	g.Reference, g.VerifiedAt = reference, &now
	duplicate := gatewaySettlementExists(c, a)
	wasCancelled := a.Status == "cancelled"
	q := gatewayPendingQuote(c, p, now)
	a.Status, a.FailureCode = "paid-external-review", "carbon_external_review"
	recordVerifiedGatewayFinance(w, a, now)
	if duplicate || wasCancelled || q == nil || q.ID != a.QuoteID || q.PaymentMethod.GatewayProvider != carbonProvider ||
		gatewayFunds(q) != a.Amount || requirePurchaseAccess(*w, p.UserID) != nil {
		return nil
	}
	before := messageEventIDs(*w)
	if _, err := finalizePurchaseWithExternal(w, identity.User{}, PurchaseAdminInput{ID: p.ID, Version: p.Version}, a.ID+":paid", now, a.Amount); err != nil {
		return err
	}
	if p.Status == "confirmed" {
		a.Status, a.FailureCode = "paid", ""
		closeGatewayAttempts(c, p.ID, a.ID, "order_paid", now)
	}
	enqueueCommerceMessages(w, before, now)
	return nil
}
