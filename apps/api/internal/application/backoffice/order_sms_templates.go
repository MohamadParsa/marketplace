package backoffice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

const (
	customerDefaultSMS    = "customer.default"
	sellerRegistrationSMS = "seller.order.accepted"
	supportSupplySMS      = "staff.supply.exception"
	smsValueLimit         = 25
)

type SMSPlaceholder struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Example string `json:"example"`
}

var orderSMSPlaceholders = []SMSPlaceholder{
	{"site_name", "نام ویترین", "چریوا"},
	{"order_number", "شمارهٔ سفارش", "1042"},
	{"customer_name", "نام مشتری", "مشتری نمونه"},
	{"items", "نام و تعداد اقلام", "کابل شارژ × ۲، شارژر دیواری × ۱"},
	{"item_count", "تعداد واحد کالا", "3"},
	{"total_toman", "مبلغ سفارش به تومان", "750000"},
	{"store_name", "نام فروشگاه", "فروشگاه نمونه"},
	{"status", "وضعیت سفارش", "آماده‌سازی آغاز شد"},
	{"shipping_method", "روش ارسال", "پست پیشتاز"},
	{"shipping_city", "شهر مقصد", "تهران"},
	{"tracking_code", "کد رهگیری قابل اشتراک", "123456789012345678901234"},
}

var smsEventOrder = []string{
	"order.accepted", "order.paid", "order.payment-declined", "reservation.expired",
	"order.reconfirmation-required", "deposit.approved", "deposit.rejected", "fulfillment.start",
	"fulfillment.supply", "fulfillment.pack", "fulfillment.ship", "fulfillment.deliver",
	"order.cancelled", "fulfillment.items-cancelled", "supply.exception", "request.created",
	"request.approve", "request.reject", "request.receive", "request.inspect", "return.receive",
	"return.inspect", "return.replace", "return.seller-replace", "return.seller-refund",
	"refund.wallet", "refund.bank", "refund.bank-completed", "refund.bank-rejected",
}

type OrderSMSTemplateView struct {
	Event        string                       `json:"event"`
	Label        string                       `json:"label"`
	Sample       string                       `json:"sample"`
	PreviousText string                       `json:"previous_text,omitempty"`
	TemplateID   string                       `json:"template_id"`
	Parameters   []commerce.OrderSMSParameter `json:"parameters"`
	Suggested    []commerce.OrderSMSParameter `json:"suggested_parameters"`
	Fields       []SMSPlaceholder             `json:"fields"`
}

type OrderSMSTemplatesView struct {
	Version   int                    `json:"version"`
	Templates []OrderSMSTemplateView `json:"templates"`
}

type OrderSMSTemplateInput struct {
	Version    int                          `json:"version"`
	Event      string                       `json:"event"`
	TemplateID string                       `json:"template_id"`
	Parameters []commerce.OrderSMSParameter `json:"parameters"`
}

var ErrSMSTemplate = errors.New("invalid_sms_template")

func storedOrderSMSTemplates(w Workspace) commerce.OrderSMSTemplates {
	if w.Commerce != nil && w.Commerce.Integrations != nil && w.Commerce.Integrations.OrderSMSTemplates != nil {
		return *w.Commerce.Integrations.OrderSMSTemplates
	}
	return commerce.OrderSMSTemplates{}
}

func smsTemplateDefinition(event string, stored commerce.OrderSMSTemplates) OrderSMSTemplateView {
	label := customerOrderSMS[event]
	view := OrderSMSTemplateView{Event: event, Label: label, PreviousText: stored.Texts[event],
		Suggested: []commerce.OrderSMSParameter{{Name: "ORDERID", Field: "order_number"}}}
	switch event {
	case customerDefaultSMS:
		view.Label = "قالب عمومی وضعیت سفارش مشتری"
		view.Sample = "چریوا | سفارش #ORDERID#: #STATUS#. جزئیات در حساب کاربری."
		view.Suggested = append(view.Suggested, commerce.OrderSMSParameter{Name: "STATUS", Field: "status"})
	case sellerRegistrationSMS:
		view.Label = "ثبت سفارش برای فروشنده"
		view.Sample = "چریوا | سفارش #ORDERID# برای فروشگاه #STORE# ثبت شد. جزئیات در پنل فروشنده."
		view.Suggested = append(view.Suggested, commerce.OrderSMSParameter{Name: "STORE", Field: "store_name"})
	case supportSupplySMS:
		view.Label = "مشکل تأمین برای تیم پشتیبانی"
		view.Sample = "چریوا | سفارش #ORDERID# در فروشگاه #STORE# با مشکل تأمین روبه‌رو شد."
		view.Suggested = append(view.Suggested, commerce.OrderSMSParameter{Name: "STORE", Field: "store_name"})
	case "request.receive":
		view.Label = "دریافت مرجوعی در پرونده"
	case "request.inspect":
		view.Label = "نتیجهٔ بررسی پروندهٔ مرجوعی"
	case "return.receive":
		view.Label = "دریافت قلم مرجوعی"
	case "return.inspect":
		view.Label = "نتیجهٔ بررسی قلم مرجوعی"
	}
	if view.Label == "" {
		return view
	}
	if view.Sample == "" {
		view.Sample = "چریوا | سفارش #ORDERID#؛ " + label + ". جزئیات در حساب کاربری."
		if event == "fulfillment.ship" {
			view.Sample += " رهگیری: #TRACKING#"
			view.Suggested = append(view.Suggested, commerce.OrderSMSParameter{Name: "TRACKING", Field: "tracking_code"})
		}
	}
	view.Fields = orderSMSPlaceholders
	if event == sellerRegistrationSMS || event == supportSupplySMS {
		view.Fields = []SMSPlaceholder{orderSMSPlaceholders[0], orderSMSPlaceholders[1], {Name: "store_name", Label: "نام فروشگاه", Example: "فروشگاه نمونه"}}
	}
	view.Parameters = []commerce.OrderSMSParameter{}
	if binding, ok := stored.Bindings[event]; ok {
		view.TemplateID = strconv.FormatInt(int64(binding.TemplateID), 10)
		view.Parameters = append(view.Parameters, binding.Parameters...)
	}
	return view
}

func (s *Service) ReadOrderSMSTemplates(ctx context.Context, a identity.User) (OrderSMSTemplatesView, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return OrderSMSTemplatesView{}, err
	}
	if err = integrationAdmin(w, a); err != nil {
		return OrderSMSTemplatesView{}, err
	}
	stored := storedOrderSMSTemplates(w)
	view := OrderSMSTemplatesView{Version: stored.Version}
	for _, event := range append([]string{sellerRegistrationSMS, customerDefaultSMS, supportSupplySMS}, smsEventOrder...) {
		view.Templates = append(view.Templates, smsTemplateDefinition(event, stored))
	}
	return view, nil
}

func (s *Service) SaveOrderSMSTemplate(ctx context.Context, a identity.User, in OrderSMSTemplateInput, key string) (json.RawMessage, error) {
	return s.mutateCommerceState(ctx, "sms-template:"+a.ID, key, in, func(w Workspace) error {
		return integrationAdmin(w, a)
	}, func(w *Workspace, id string, now time.Time) (any, error) {
		stored := storedOrderSMSTemplates(*w)
		if in.Version != stored.Version {
			return nil, ErrConflict
		}
		definition := smsTemplateDefinition(in.Event, stored)
		if definition.Label == "" {
			return nil, ErrSMSTemplate
		}
		binding, err := validateOrderSMSBinding(*w, s.smsEnv.TemplateID, definition, in)
		if err != nil {
			return nil, err
		}
		current := stored.Bindings[in.Event]
		if current.TemplateID != binding.TemplateID || !slices.Equal(current.Parameters, binding.Parameters) {
			if binding.TemplateID == 0 {
				delete(stored.Bindings, in.Event)
			} else {
				if stored.Bindings == nil {
					stored.Bindings = map[string]commerce.OrderSMSBinding{}
				}
				stored.Bindings[in.Event] = binding
			}
			stored.Version++
			integrations(w).OrderSMSTemplates = &stored
			w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "integrations.sms.template", Target: in.Event, At: now})
			if binding.TemplateID > 0 {
				resumeWaitingOrderSMS(w, stored, now)
			}
		}
		return struct {
			Version  int                  `json:"version"`
			Template OrderSMSTemplateView `json:"template"`
		}{stored.Version, smsTemplateDefinition(in.Event, stored)}, nil
	}, nil, false)
}

func validateOrderSMSBinding(w Workspace, otpTemplate int32, definition OrderSMSTemplateView, in OrderSMSTemplateInput) (commerce.OrderSMSBinding, error) {
	raw := normalizeDigits(in.TemplateID)
	if raw == "" {
		return commerce.OrderSMSBinding{}, nil
	}
	if saved := smsSettings(w); saved != nil {
		otpTemplate = saved.TemplateID
	}
	id, err := strconv.ParseUint(raw, 10, 31)
	if err != nil || id == 0 || int32(id) == otpTemplate || len(in.Parameters) == 0 || len(in.Parameters) > len(definition.Fields) {
		return commerce.OrderSMSBinding{}, ErrSMSTemplate
	}
	binding := commerce.OrderSMSBinding{TemplateID: int32(id), Parameters: make([]commerce.OrderSMSParameter, 0, len(in.Parameters))}
	seen := map[string]bool{}
	for _, parameter := range in.Parameters {
		parameter.Name, parameter.Field = strings.TrimSpace(parameter.Name), strings.TrimSpace(parameter.Field)
		name := strings.ToUpper(parameter.Name)
		if len(parameter.Name) > 40 || !smsOTPParameter.MatchString(parameter.Name) || seen[name] ||
			!slices.ContainsFunc(definition.Fields, func(field SMSPlaceholder) bool { return field.Name == parameter.Field }) {
			return commerce.OrderSMSBinding{}, ErrSMSTemplate
		}
		seen[name] = true
		binding.Parameters = append(binding.Parameters, parameter)
	}
	return binding, nil
}

func orderSMSBinding(stored commerce.OrderSMSTemplates, key string) commerce.OrderSMSBinding {
	if binding := stored.Bindings[key]; binding.TemplateID > 0 {
		return binding
	}
	if customerOrderSMS[key] != "" {
		return stored.Bindings[customerDefaultSMS]
	}
	return commerce.OrderSMSBinding{}
}

func resumeWaitingOrderSMS(w *Workspace, stored commerce.OrderSMSTemplates, now time.Time) {
	for i := range w.Commerce.Messages {
		m := &w.Commerce.Messages[i]
		if m.Channel == commerce.OrderAlertSMS && m.Status == commerce.MessageAwaitingSMSTemplate &&
			m.SMS != nil && orderSMSBinding(stored, m.SMS.TemplateKey).TemplateID > 0 {
			m.Status, m.DueAt = "pending", now
		}
	}
}

func orderSMSDelivery(stored commerce.OrderSMSTemplates, msg *commerce.OrderSMSMessage) *commerce.SMSDelivery {
	binding := orderSMSBinding(stored, msg.TemplateKey)
	if binding.TemplateID == 0 {
		return nil
	}
	out := &commerce.SMSDelivery{TemplateID: binding.TemplateID, Parameters: make([]commerce.SMSValue, 0, len(binding.Parameters))}
	for _, p := range binding.Parameters {
		value := msg.Values[p.Field]
		if value == "" {
			value = "—"
		}
		out.Parameters = append(out.Parameters, commerce.SMSValue{Name: p.Name, Value: value})
	}
	return out
}

func orderSMSFields(w Workspace, p commerce.Purchase, event commerce.OrderEvent, customer User) map[string]string {
	values := map[string]string{
		"site_name": smsSiteName(p), "order_number": strconv.FormatInt(p.Number, 10), "customer_name": customer.Name,
		"status": orderSMSStatus(event.Action),
	}
	var order *orders.Order
	for i := range w.Orders {
		o := &w.Orders[i]
		if o.ID == event.OrderID && (o.PurchaseID == p.ID || slices.Contains(p.OrderIDs, o.ID)) {
			order = o
			break
		}
	}
	if order != nil && order.DispatchIdentifier == "tracking" && len(order.DispatchIdentifiers) > 0 {
		code := strings.Join(order.DispatchIdentifiers, "، ")
		if limitSMSParameter(code) == code {
			values["tracking_code"] = code
		} else {
			values["tracking_code"] = "در حساب کاربری"
		}
	}
	if q := findQuote(w.Commerce, p.QuoteID); q != nil {
		values["total_toman"] = commerce.Toman(q.Total)
		values["shipping_city"] = q.Address.City
		var items, stores, methods []string
		var count int
		for _, line := range q.Lines {
			if order == nil || order.StoreID == line.StoreID {
				items = append(items, fmt.Sprintf("%s × %d", line.Name, line.Quantity))
				count += line.Quantity
			}
		}
		for _, shipment := range q.Shipments {
			if order == nil || order.StoreID == shipment.StoreID {
				if shipment.StoreName != "" && !slices.Contains(stores, shipment.StoreName) {
					stores = append(stores, shipment.StoreName)
				}
				if shipment.Method.Name != "" && !slices.Contains(methods, shipment.Method.Name) {
					methods = append(methods, shipment.Method.Name)
				}
			}
		}
		values["items"], values["item_count"] = strings.Join(items, "، "), strconv.Itoa(count)
		values["store_name"], values["shipping_method"] = strings.Join(stores, "، "), strings.Join(methods, "، ")
	}
	return values
}

// Keep statuses that exceed the provider's limit complete and unambiguous in the generic template.
func orderSMSStatus(event string) string {
	switch event {
	case "order.payment-declined":
		return "پرداخت ناموفق"
	case "order.reconfirmation-required":
		return "نیازمند تأیید شما"
	case "reservation.expired":
		return "پایان مهلت رزرو"
	case "fulfillment.supply":
		return "تأمین اقلام انجام شد"
	case "fulfillment.pack":
		return "در حال بسته‌بندی"
	case "fulfillment.items-cancelled":
		return "اقلام سفارش لغو شد"
	case "supply.exception":
		return "نیاز به پیگیری تأمین"
	case "request.created":
		return "درخواست ثبت شد"
	case "request.receive", "return.receive":
		return "مرجوعی دریافت شد"
	case "request.inspect", "return.inspect":
		return "مرجوعی بررسی شد"
	case "return.seller-replace":
		return "کالای جایگزین ارسال شد"
	case "return.seller-refund":
		return "بازپرداخت فروشنده"
	case "refund.wallet":
		return "واریز به کیف پول"
	case "refund.bank":
		return "درخواست بازپرداخت"
	case "refund.bank-completed":
		return "بازپرداخت بانکی انجام شد"
	case "refund.bank-rejected":
		return "بازپرداخت بانکی رد شد"
	default:
		return customerOrderSMS[event]
	}
}

func smsSiteName(p commerce.Purchase) string {
	if p.VitrineName != "" {
		return p.VitrineName
	}
	return "چریوا"
}

func orderSMSSnapshot(key string, fields map[string]string) *commerce.OrderSMSMessage {
	for field, text := range fields {
		fields[field] = limitSMSParameter(strings.Join(strings.Fields(text), " "))
	}
	return &commerce.OrderSMSMessage{TemplateKey: key, Values: fields}
}

// SMS.ir rejects parameter values beyond 25 characters. Count UTF-16 code
// units to keep non-BMP characters within the provider's limit as well.
func limitSMSParameter(text string) string {
	units, cut := 0, 0
	for index, r := range text {
		if units < smsValueLimit {
			cut = index
		}
		units++
		if r > 0xffff {
			units++
		}
		if units > smsValueLimit {
			return text[:cut] + "…"
		}
	}
	return text
}
