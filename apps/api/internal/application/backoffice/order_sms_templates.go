package backoffice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
)

const smsTemplateLimit = 500
const smsMessageLimit = 700

var smsPlaceholder = regexp.MustCompile(`\{\{([a-z_]+)\}\}`)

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
	{"shipping_method", "روش ارسال", "پست پیشتاز"},
	{"shipping_city", "شهر مقصد", "تهران"},
	{"tracking_code", "کد رهگیری قابل اشتراک", "123456789012345678901234"},
	{"tracking_detail", "عبارت رهگیری، در صورت وجود کد", " رهگیری: 123456789012345678901234"},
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
	Event      string `json:"event"`
	Label      string `json:"label"`
	Text       string `json:"text"`
	Default    string `json:"default"`
	Customized bool   `json:"customized"`
}

type OrderSMSTemplatesView struct {
	Version      int                    `json:"version"`
	MaxLength    int                    `json:"max_length"`
	MessageLimit int                    `json:"message_limit"`
	Templates    []OrderSMSTemplateView `json:"templates"`
	Placeholders []SMSPlaceholder       `json:"placeholders"`
}

type OrderSMSTemplateInput struct {
	Version int    `json:"version"`
	Event   string `json:"event"`
	Text    string `json:"text"`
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
	view := OrderSMSTemplateView{Event: event, Label: label}
	if label == "" {
		return view
	}
	view.Default = "{{site_name}}؛ سفارش {{order_number}}؛ " + label + ". جزئیات در حساب کاربری شما."
	switch event {
	case "request.receive":
		view.Label = "دریافت مرجوعی در پرونده"
	case "request.inspect":
		view.Label = "نتیجهٔ بررسی پروندهٔ مرجوعی"
	case "return.receive":
		view.Label = "دریافت قلم مرجوعی"
	case "return.inspect":
		view.Label = "نتیجهٔ بررسی قلم مرجوعی"
	}
	if event == "fulfillment.ship" {
		view.Default += "{{tracking_detail}}"
	}
	view.Text = stored.Texts[event]
	view.Customized = view.Text != ""
	if !view.Customized {
		view.Text = view.Default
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
	view := OrderSMSTemplatesView{Version: stored.Version, MaxLength: smsTemplateLimit, MessageLimit: smsMessageLimit, Placeholders: orderSMSPlaceholders}
	for _, event := range smsEventOrder {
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
		text := strings.TrimSpace(in.Text)
		if definition.Label == "" || !validOrderSMSTemplate(text) {
			return nil, ErrSMSTemplate
		}
		if text == definition.Default {
			text = ""
		}
		if stored.Texts[in.Event] != text {
			if stored.Texts == nil {
				stored.Texts = map[string]string{}
			}
			if text == "" {
				delete(stored.Texts, in.Event)
			} else {
				stored.Texts[in.Event] = text
			}
			stored.Version++
			integrations(w).OrderSMSTemplates = &stored
			w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "integrations.sms.template", Target: in.Event, At: now})
		}
		return struct {
			Version  int                  `json:"version"`
			Template OrderSMSTemplateView `json:"template"`
		}{stored.Version, smsTemplateDefinition(in.Event, stored)}, nil
	}, nil, false)
}

func validOrderSMSTemplate(text string) bool {
	if !textBound(text, smsTemplateLimit) {
		return false
	}
	for _, match := range smsPlaceholder.FindAllStringSubmatch(text, -1) {
		if !slices.ContainsFunc(orderSMSPlaceholders, func(field SMSPlaceholder) bool { return field.Name == match[1] }) {
			return false
		}
	}
	literal := smsPlaceholder.ReplaceAllString(text, "")
	return !strings.Contains(literal, "{{") && !strings.Contains(literal, "}}")
}

func renderOrderSMS(w Workspace, p commerce.Purchase, event commerce.OrderEvent, customer User) string {
	template := smsTemplateDefinition(event.Action, storedOrderSMSTemplates(w))
	values := map[string]string{
		"site_name": p.VitrineName, "order_number": strconv.FormatInt(p.Number, 10), "customer_name": customer.Name,
	}
	if values["site_name"] == "" {
		values["site_name"] = "چریوا"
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
		values["tracking_code"] = strings.Join(order.DispatchIdentifiers, "، ")
		values["tracking_detail"] = " رهگیری: " + values["tracking_code"]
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
		values["items"], values["item_count"] = limitSMS(strings.Join(items, "، "), 250), strconv.Itoa(count)
		values["store_name"], values["shipping_method"] = strings.Join(stores, "، "), strings.Join(methods, "، ")
	}
	out := smsPlaceholder.ReplaceAllStringFunc(template.Text, func(token string) string {
		return values[token[2:len(token)-2]]
	})
	out = strings.TrimSpace(out)
	if out == "" {
		out = values["site_name"] + "؛ سفارش " + values["order_number"] + "؛ " + template.Label + "."
	}
	return limitSMS(out, smsMessageLimit)
}

func limitSMS(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit-1]) + "…"
}
