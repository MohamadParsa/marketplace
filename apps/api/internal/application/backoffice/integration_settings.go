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

var BaleEventTypes = []string{"order.accepted", "order.paid", "supply.exception", "fulfillment.ship", "fulfillment.deliver", "request.created", "support.ticket.created", "support.ticket.customer-replied"}

type BaleSettingsInput struct {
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
	Enabled         bool     `json:"enabled"`
	ChatID          string   `json:"chat_id"`
	BackofficeURL   string   `json:"backoffice_url"`
	Events          []string `json:"events"`
	TokenConfigured bool     `json:"token_configured"`
}
type IntegrationSettingsView struct {
	Version             int              `json:"version"`
	Bale                BaleSettingsView `json:"bale"`
	CredentialsWritable bool             `json:"credentials_writable"`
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
	return IntegrationSettingsView{Version: v.Version, CredentialsWritable: s.gatewayCipher != nil, Bale: BaleSettingsView{b.Enabled, b.ChatID, b.BackofficeURL, append([]string{}, b.Events...), b.EncryptedToken != ""}}
}
func (s *Service) ReadIntegrationSettings(ctx context.Context, a identity.User) (IntegrationSettingsView, error) {
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return IntegrationSettingsView{}, e
	}
	if e = integrationAdmin(w, a); e != nil {
		return IntegrationSettingsView{}, e
	}
	return s.integrationView(*integrations(&w)), nil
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
		b.ChatID = strings.TrimSpace(input.ChatID)
		b.BackofficeURL = strings.TrimRight(strings.TrimSpace(input.BackofficeURL), "/")
		b.Enabled = input.Enabled
		b.Events = []string{}
		for _, event := range input.Events {
			if !slices.Contains(BaleEventTypes, event) || slices.Contains(b.Events, event) {
				return nil, ErrInvalid
			}
			b.Events = append(b.Events, event)
		}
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
		if b.Enabled && (b.EncryptedToken == "" || b.ChatID == "" || b.BackofficeURL == "" || len(b.Events) == 0) {
			return nil, ErrInvalid
		}
		v.Bale = b
		v.Version++
		w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "integrations.bale.settings", At: now})
		return s.integrationView(*v), nil
	})
}

// Credentials are resolved only inside the worker, never from a browser payload.
func (s *Service) BaleMessageCredentials(ctx context.Context, m commerce.Message) (string, bool, error) {
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return "", false, e
	}
	if w.Commerce == nil || w.Commerce.Integrations == nil {
		return "", false, nil
	}
	b := w.Commerce.Integrations.Bale
	if !b.Enabled || b.EncryptedToken == "" || b.ChatID != m.Recipient || !slices.Contains(b.Events, m.Event) {
		return "", false, nil
	}
	token, e := s.openIntegrationSecret("bale-token", b.EncryptedToken)
	return token, true, e
}
func enqueueBaleEvent(w *Workspace, p commerce.Purchase, eventID, event, storeID string, now time.Time) {
	if w.Commerce == nil || w.Commerce.Integrations == nil {
		return
	}
	b := w.Commerce.Integrations.Bale
	if !b.Enabled || !slices.Contains(b.Events, event) {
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
	text := fmt.Sprintf("چریوا\nسفارش: %d\nفروشگاه: %s\nمبلغ کل سفارش: %s تومان\n%s\n%s/orders/%s", p.Number, storeSummary, amount, label, b.BackofficeURL, url.PathEscape(p.ID))
	enqueueMessage(w, commerce.Message{ID: hashToken(eventID + ":bale:" + b.ChatID), Event: event, PurchaseNumber: p.Number, Channel: "bale", Recipient: b.ChatID, Text: text, CreatedAt: now})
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
			if p == nil {
				continue
			}
			eventID := "case:" + c.ID
			enqueueBaleEvent(w, *p, eventID, "supply.exception", o.StoreID, now)
			for _, u := range w.Users {
				a, ok := w.BackofficeIdentity(u)
				if ok && u.Active && u.Phone != "" && allowsAction(a, OrdersRequestsReview) {
					enqueueMessage(w, commerce.Message{ID: hashToken(eventID + ":support-sms:" + u.ID), Event: "supply.exception", PurchaseNumber: p.Number, Channel: "sms", Recipient: u.Phone, RecipientUserID: u.ID, Text: fmt.Sprintf("چریوا؛ سفارش %d؛ مشکل تأمین در فروشگاه %s. پرونده را در پنل پشتیبانی بررسی کنید.", p.Number, o.StoreID), CreatedAt: now})
				}
			}
		}
	}
}
