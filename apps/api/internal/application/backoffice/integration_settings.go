package backoffice

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

var BaleEventTypes = []string{"order.accepted", "order.paid", "supply.exception", "fulfillment.ship", "fulfillment.deliver", "request.created", BaleGeneralTicket, BaleOrderTicket, BaleGeneralReply, BaleOrderReply, BaleStockStoreZero, BaleStockGlobalZero, BalePriceHigh, BalePriceLow, BaleDiscountOutlier, BaleSettlementDue}

type BaleSettingsInput struct {
	Shared        bool     `json:"shared,omitempty"`
	Enabled       bool     `json:"enabled"`
	ChatID        string   `json:"chat_id"`
	BackofficeURL string   `json:"backoffice_url"`
	Events        []string `json:"events"`
	Token         string   `json:"token,omitempty"`
	ClearToken    bool     `json:"clear_token,omitempty"`
}
type IntegrationSettingsInput struct {
	Version int                `json:"version"`
	Bale    *BaleSettingsInput `json:"bale,omitempty"`
}
type BaleSettingsView struct {
	Groups          []commerce.BaleGroup `json:"groups"`
	Enabled         bool                 `json:"enabled"`
	ChatID          string               `json:"chat_id"`
	BackofficeURL   string               `json:"backoffice_url"`
	Events          []string             `json:"events"`
	TokenConfigured bool                 `json:"token_configured"`
}
type IntegrationSettingsView struct {
	Version             int              `json:"version"`
	Bale                BaleSettingsView `json:"bale"`
	CredentialsWritable bool             `json:"credentials_writable"`
}

// The editor response is separate from the settings mutation view, which is kept in the idempotency ledger.
type IntegrationSettingsEditorView struct {
	IntegrationSettingsView
	BaleToken           string `json:"bale_token,omitempty"`
	CredentialReadError bool   `json:"credential_read_error,omitempty"`
}

func integrationAdmin(w Workspace, a identity.User) error {
	if a.Surface != identity.SurfaceBackoffice {
		return ErrForbidden
	}
	a, e := currentActor(w, a)
	if e != nil || a.Role != identity.RoleSuperAdmin {
		return ErrForbidden
	}
	return nil
}
func integrations(w *Workspace) *commerce.Integrations {
	c := commerceState(w)
	if c.Integrations == nil {
		c.Integrations = &commerce.Integrations{}
	}
	return c.Integrations
}
func (s *Service) integrationView(v commerce.Integrations) IntegrationSettingsView {
	b := v.Bale
	return IntegrationSettingsView{Version: v.Version, CredentialsWritable: s.gatewayCipher != nil, Bale: BaleSettingsView{Groups: effectiveBaleGroups(&v), Enabled: b.Enabled, ChatID: b.ChatID, BackofficeURL: b.BackofficeURL, Events: append([]string{}, b.Events...), TokenConfigured: b.EncryptedToken != ""}}
}
func (s *Service) ReadIntegrationSettings(ctx context.Context, a identity.User) (IntegrationSettingsEditorView, error) {
	w, e := s.snapshotWithoutBannerMedia(ctx)
	if e != nil {
		return IntegrationSettingsEditorView{}, e
	}
	if e = integrationAdmin(w, a); e != nil {
		return IntegrationSettingsEditorView{}, e
	}
	v := integrations(&w)
	token, err := s.openIntegrationSecret("bale-token", v.Bale.EncryptedToken)
	return IntegrationSettingsEditorView{IntegrationSettingsView: s.integrationView(*v), BaleToken: token, CredentialReadError: err != nil}, nil
}
func (s *Service) sealIntegrationSecret(name, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if s.gatewayCipher == nil {
		return "", ErrGatewayKeyUnavailable
	}
	nonce := make([]byte, s.gatewayCipher.NonceSize())
	if _, e := rand.Read(nonce); e != nil {
		return "", e
	}
	return base64.StdEncoding.EncodeToString(s.gatewayCipher.Seal(nonce, nonce, []byte(value), []byte("cherriva:integration:v1:"+name))), nil
}
func (s *Service) openIntegrationSecret(name, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if s.gatewayCipher == nil {
		return "", ErrGatewayKeyUnavailable
	}
	raw, e := base64.StdEncoding.DecodeString(value)
	if e != nil || len(raw) < s.gatewayCipher.NonceSize() {
		return "", ErrGatewayKeyUnavailable
	}
	n := s.gatewayCipher.NonceSize()
	plain, e := s.gatewayCipher.Open(nil, raw[:n], raw[n:], []byte("cherriva:integration:v1:"+name))
	if e != nil {
		return "", ErrGatewayKeyUnavailable
	}
	return string(plain), nil
}
func (s *Service) validIntegrationOrigin(value string) bool {
	u, e := url.Parse(value)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return false
	}
	return u.Scheme == "https" || s.gatewayLocalCallback && u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}
func (s *Service) SaveIntegrationSettings(ctx context.Context, a identity.User, in IntegrationSettingsInput, key string) (json.RawMessage, error) {
	return s.mutateCommerce(ctx, "integration-settings:"+a.ID, key, in, func(w Workspace) error { return integrationAdmin(w, a) }, func(w *Workspace, id string, now time.Time) (any, error) {
		v := integrations(w)
		if in.Version != v.Version {
			return nil, ErrConflict
		}
		if in.Bale == nil {
			return nil, ErrInvalid
		}
		input := in.Bale
		b := v.Bale
		if !input.Shared {
			if v.BaleGroups != nil {
				return nil, ErrConflict
			}
			b.ChatID = strings.TrimSpace(input.ChatID)
			b.Enabled = input.Enabled
			if !validBaleEvents(input.Events) {
				return nil, ErrInvalid
			}
			b.Events = append([]string{}, input.Events...)
		}
		b.BackofficeURL = strings.TrimRight(strings.TrimSpace(input.BackofficeURL), "/")
		if input.ClearToken && input.Token != "" {
			return nil, ErrInvalid
		}
		if input.ClearToken {
			b.EncryptedToken = ""
		}
		if input.Token != "" {
			if !regexp.MustCompile(`^[0-9]{1,24}:[A-Za-z0-9_-]{10,256}$`).MatchString(input.Token) {
				return nil, ErrInvalid
			}
			encrypted, e := s.sealIntegrationSecret("bale-token", input.Token)
			if e != nil {
				return nil, e
			}
			b.EncryptedToken = encrypted
		}
		if b.ChatID != "" && !regexp.MustCompile(`^-?[1-9][0-9]{0,19}$`).MatchString(b.ChatID) {
			return nil, ErrInvalid
		}
		if !textBound(b.BackofficeURL, 2048) || b.BackofficeURL != "" && !s.validIntegrationOrigin(b.BackofficeURL) {
			return nil, ErrInvalid
		}
		if !input.Shared && b.Enabled && b.ChatID == "" {
			return nil, ErrInvalid
		}
		next := *v
		next.Bale = b
		for _, group := range effectiveBaleGroups(&next) {
			if group.Enabled && (b.EncryptedToken == "" || group.ChatID == "" || b.BackofficeURL == "" || len(group.Events) == 0) {
				return nil, ErrInvalid
			}
		}
		v.Bale = b
		cancelObsoleteBaleMessages(w.Commerce.Messages, v, now)
		v.Version++
		w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "integrations.bale.settings", At: now})
		view := s.integrationView(*v)
		if input.Shared {
			view.Bale.Groups = nil // The unbounded list is returned only by GET.
		}
		return view, nil
	})
}

// Delivery always resolves credentials from storage, never from a browser payload.
func (s *Service) BaleMessageCredentials(ctx context.Context, m commerce.Message) (string, bool, error) {
	w, e := s.snapshotWithoutBannerMedia(ctx)
	if e != nil {
		return "", false, e
	}
	if w.Commerce == nil || w.Commerce.Integrations == nil {
		return "", false, nil
	}
	v := w.Commerce.Integrations
	if v.Bale.EncryptedToken == "" || !validBaleMessage(v, m) {
		return "", false, nil
	}
	token, e := s.openIntegrationSecret("bale-token", v.Bale.EncryptedToken)
	return token, true, e
}
func enqueueBaleEvent(w *Workspace, p commerce.Purchase, eventID, event, storeID string, now time.Time) {
	if !baleEventEnabled(w, event) {
		return
	}
	amount := "0"
	if q := findQuote(w.Commerce, p.QuoteID); q != nil {
		amount = commerce.Toman(q.Total)
	}
	stores := []string{}
	for _, o := range w.Orders {
		if o.PurchaseID == p.ID && (storeID == "" || storeID == o.StoreID) {
			name := o.StoreDisplayName
			if name == "" {
				name = o.StoreID
			}
			if !slices.Contains(stores, name) {
				stores = append(stores, name)
			}
		}
	}
	label := orderCustomerDescription(event)
	if event == "order.accepted" {
		_, payment := purchaseStatuses(p)
		if payment == "paid" {
			label = "سفارش ثبت شد؛ پرداخت تأیید شده است."
		} else {
			label = "سفارش ثبت شد؛ در انتظار تأیید پرداخت است."
		}
	}
	if event == "request.created" {
		for _, r := range w.Commerce.OrderRequests {
			if r.PurchaseID == p.ID && hashToken(r.ID+":created") == eventID {
				if r.Kind == "return" {
					label = "درخواست مرجوعی ثبت شد."
				} else {
					label = "درخواست لغو ثبت شد."
				}
			}
		}
	}
	if event == "supply.exception" {
		label = "عدم تأمین ثبت شد؛ نیازمند رسیدگی عملیات است."
	}
	storeSummary := strings.Join(stores, "، ")
	if len([]rune(storeSummary)) > 1000 {
		storeSummary = string([]rune(storeSummary)[:1000]) + "…"
	}
	message := fmt.Sprintf("چریوا\nسفارش: %d\nفروشگاه: %s\nمبلغ کل سفارش: %s تومان\n%s", p.Number, storeSummary, amount, label)
	enqueueBaleNotice(w, eventID, event, message, "/orders/"+url.PathEscape(p.ID), p.Number, now)
}

func enqueueCaseMessages(w *Workspace, before map[string]bool, now time.Time) {
	for _, c := range w.Cases {
		if before["case:"+c.ID] || c.Kind != "عدم تأمین" {
			continue
		}
		for _, o := range w.Orders {
			if o.ID != c.OrderID {
				continue
			}
			p := findPurchase(w.Commerce, o.PurchaseID)
			if p == nil || isLocalPaymentTestPurchase(w.Commerce, p) {
				continue
			}
			eventID := "case:" + c.ID
			enqueueBaleEvent(w, *p, eventID, "supply.exception", o.StoreID, now)
			enqueueCustomerOrderSMS(w, *p, commerce.OrderEvent{ID: eventID, OrderID: o.ID, Action: "supply.exception"}, now)
			for _, u := range w.Users {
				a, ok := w.BackofficeIdentity(u)
				if ok && u.Active && u.Phone != "" && allowsAction(a, OrdersRequestsReview) {
					enqueueMessage(w, commerce.Message{ID: hashToken(eventID + ":support-sms:" + u.ID), Event: "supply.exception", PurchaseNumber: p.Number, Channel: commerce.OrderAlertSMS, Recipient: u.Phone, RecipientUserID: u.ID, SMS: orderSMSSnapshot(supportSupplySMS, map[string]string{
						"site_name": smsSiteName(*p), "order_number": fmt.Sprint(p.Number), "store_name": o.StoreDisplayName,
					}), CreatedAt: now})
				}
			}
		}
	}
}
