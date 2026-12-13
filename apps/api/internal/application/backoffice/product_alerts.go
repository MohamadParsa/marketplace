package backoffice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const ProductAlertInterval = 2 * time.Minute

var (
	ErrProductEmailUnavailable = errors.New("product_email_unavailable")
	ErrProductEmailRequired    = errors.New("product_email_required")
	ErrProductEmailRateLimited = errors.New("product_email_rate_limited")
)

type ProductAlertChoices struct {
	Stock    bool `json:"stock"`
	Discount bool `json:"discount"`
	Cheaper  bool `json:"cheaper"`
}

func (c ProductAlertChoices) Any() bool { return c.Stock || c.Discount || c.Cheaper }

type ProductAlertState struct {
	ProductAlertChoices
	Available  bool   `json:"available"`
	Email      string `json:"email,omitempty"`
	EmailReady bool   `json:"email_ready"`
	Verified   bool   `json:"verified"`
	Price      *int64 `json:"price"`
}

type ProductAlert struct {
	ID, UserID, ProductID, VariantID, Email, Consent string
	Version                                          int64
	Choices                                          ProductAlertChoices
	BaselinePrice, ObservedDiscount                  int64
	NextCheck                                        time.Time
}

type ProductAlertContact struct {
	Email     string
	Verified  bool
	Challenge string
	ExpiresAt time.Time
}

type ProductAlertEmail struct {
	ID, UserID, Email, AlertID, Consent, Challenge string
	Subject, Body                                  string
	Attempt                                        int
}

type ProductAlertStore interface {
	ReadProductAlert(context.Context, string, string) (ProductAlert, ProductAlertContact, error)
	SaveProductAlert(context.Context, ProductAlert, ProductAlertContact, ProductAlertEmail, time.Time) (bool, error)
	ConfirmProductAlertEmail(context.Context, string, time.Time) error
	DueProductAlerts(context.Context, time.Time, int) ([]ProductAlert, error)
	ObserveProductAlert(context.Context, ProductAlert, ProductAlertEmail, time.Time) error
	ClaimProductAlertEmail(context.Context, time.Time) (*ProductAlertEmail, error)
	FinishProductAlertEmail(context.Context, ProductAlertEmail, string, time.Time) error
}

type ProductEmailSender interface {
	SendProductEmail(context.Context, ProductAlertEmail) string
}

type alertObservation struct {
	Product, Variant, Name, URL string
	Price                       int64
	Discount                    int64
}

func (s *Service) ConfigureProductAlerts(sender ProductEmailSender, origin string, allowHTTP bool) error {
	if sender == nil {
		return nil
	}
	base, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || (base.Path != "" && base.Path != "/") ||
		(base.Scheme != "https" && !(allowHTTP && base.Scheme == "http" && (base.Hostname() == "localhost" || base.Hostname() == "127.0.0.1" || base.Hostname() == "::1"))) {
		return ErrInvalid
	}
	s.productAlertSender, s.productAlertOrigin = sender, strings.TrimSuffix(base.String(), "/")
	return nil
}

func alertHash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func alertToken() (string, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(secret[:]), nil
}

func alertID(user, product, variant string) string {
	return alertHash(user + "\x00" + product + "\x00" + variant)
}

func (s *Service) alertProduct(ctx context.Context, product, variant string) (alertObservation, error) {
	id, err := s.resolveCatalogToken(ctx, "product", product)
	if err != nil {
		return alertObservation{}, err
	}
	w, err := s.publicSnapshot(ctx, id)
	if err != nil {
		return alertObservation{}, err
	}
	p, err := publicProduct(w, id)
	if err != nil {
		return alertObservation{}, err
	}
	variant, err = ResolvePublicReference("v", variant)
	if err != nil {
		return alertObservation{}, err
	}
	observation := alertObservation{Product: p.ID, Variant: variant, Name: p.Name, URL: ProductURL(p)}
	if variant != "" {
		found := false
		for _, v := range productVariants(w, p) {
			if v.ID == variant {
				found = true
				break
			}
		}
		if !found {
			return alertObservation{}, ErrNotFound
		}
		observation.URL += "?" + (url.Values{"variant": {PublicReference("v", variant)}}).Encode()
	}
	for _, o := range publicOffers(w, p) {
		if variant != "" && o.VariantID != variant {
			continue
		}
		// publicOffers is ordered by the same cash price used in the public listing.
		observation.Price = o.Price
		observation.Discount = max(0, o.RegularPrice-o.Price)
		break
	}
	return observation, nil
}

func productAlertEmail(actor identity.User) string {
	address := strings.TrimSpace(actor.Email)
	parsed, err := mail.ParseAddress(address)
	if err != nil || !strings.EqualFold(parsed.Address, address) || len(address) > 254 {
		return ""
	}
	return strings.ToLower(address)
}

func (s *Service) GetProductAlert(ctx context.Context, actor identity.User, product, variant string) (ProductAlertState, error) {
	o, err := s.alertProduct(ctx, product, variant)
	if err != nil {
		return ProductAlertState{}, err
	}
	out := ProductAlertState{Available: o.Price > 0, Email: productAlertEmail(actor)}
	if o.Price > 0 {
		out.Price = &o.Price
	}
	store, ok := s.repository.(ProductAlertStore)
	out.EmailReady = ok && s.productAlertSender != nil
	if !ok {
		return out, nil
	}
	row, contact, err := store.ReadProductAlert(ctx, actor.ID, alertID(actor.ID, o.Product, o.Variant))
	if err != nil {
		return out, err
	}
	if row.Email == out.Email {
		out.ProductAlertChoices = row.Choices
	}
	out.Verified = contact.Email == out.Email && contact.Verified
	return out, nil
}

func (s *Service) SaveProductAlert(ctx context.Context, actor identity.User, product, variant string, choices ProductAlertChoices) (ProductAlertState, error) {
	store, ok := s.repository.(ProductAlertStore)
	if !ok || (choices.Any() && s.productAlertSender == nil) {
		return ProductAlertState{}, ErrProductEmailUnavailable
	}
	o, err := s.alertProduct(ctx, product, variant)
	if err != nil {
		return ProductAlertState{}, err
	}
	email := productAlertEmail(actor)
	if choices.Any() && email == "" {
		return ProductAlertState{}, ErrProductEmailRequired
	}
	if choices.Any() && ((o.Price == 0) != choices.Stock || choices.Stock && (choices.Cheaper || choices.Discount)) {
		return ProductAlertState{}, ErrConflict
	}
	token, err := alertToken()
	if err != nil {
		return ProductAlertState{}, err
	}
	challenge := alertHash(token)
	now := s.clock.Now()
	a := ProductAlert{ID: alertID(actor.ID, o.Product, o.Variant), UserID: actor.ID, ProductID: o.Product, VariantID: o.Variant,
		Email: email, Consent: challenge, Choices: choices, BaselinePrice: o.Price, ObservedDiscount: o.Discount, NextCheck: now.Add(ProductAlertInterval)}
	contact := ProductAlertContact{Email: email, Challenge: challenge, ExpiresAt: now.Add(24 * time.Hour)}
	m := ProductAlertEmail{ID: challenge, UserID: actor.ID, Email: email, Challenge: challenge,
		Subject: "تأیید ایمیل اعلان‌های چریوا",
		Body:    "برای فعال‌کردن اعلان‌های محصول، مالکیت این ایمیل را تأیید کنید.\n\n" + s.productAlertOrigin + "/product-alerts/confirm#token=" + token}
	verified, err := store.SaveProductAlert(ctx, a, contact, m, now)
	out := ProductAlertState{ProductAlertChoices: choices, Available: o.Price > 0, Email: email, EmailReady: s.productAlertSender != nil, Verified: verified}
	if o.Price > 0 {
		out.Price = &o.Price
	}
	return out, err
}

func (s *Service) ConfirmProductAlertEmail(ctx context.Context, token string) error {
	store, ok := s.repository.(ProductAlertStore)
	if !ok {
		return ErrProductEmailUnavailable
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return ErrInvalid
	}
	return store.ConfirmProductAlertEmail(ctx, alertHash(token), s.clock.Now())
}

func productAlertEvents(a *ProductAlert, now alertObservation) []string {
	var reasons []string
	if now.Price > 0 {
		if a.Choices.Stock {
			reasons = append(reasons, "دوباره موجود شد")
			a.Choices.Stock = false
		}
		if a.Choices.Discount && now.Discount > 0 && now.Discount > a.ObservedDiscount {
			reasons = append(reasons, "تخفیف تازه دارد")
			a.Choices.Discount = false
		}
		if a.Choices.Cheaper && a.BaselinePrice > 0 && now.Price < a.BaselinePrice {
			reasons = append(reasons, "ارزان‌تر شد")
			a.Choices.Cheaper = false
		}
	}
	if now.Price > 0 {
		a.ObservedDiscount = now.Discount
	}
	return reasons
}

// No catalog read or write occurs when the indexed subscription schedule is empty.
func (s *Service) RunProductAlertsOnce(ctx context.Context) error {
	store, ok := s.repository.(ProductAlertStore)
	if !ok || s.productAlertSender == nil {
		return nil
	}
	now := s.clock.Now()
	rows, err := store.DueProductAlerts(ctx, now, 24)
	if err != nil {
		return err
	}
	type known struct {
		observation alertObservation
		err         error
	}
	observations := map[[2]string]known{}
	var runError error
	for _, a := range rows {
		key := [2]string{a.ProductID, a.VariantID}
		item, ok := observations[key]
		if !ok {
			item.observation, item.err = s.alertProduct(ctx, a.ProductID, a.VariantID)
			observations[key] = item
		}
		var m ProductAlertEmail
		a.NextCheck = now.Add(ProductAlertInterval)
		switch {
		case errors.Is(item.err, ErrNotFound):
			a.Choices = ProductAlertChoices{}
		case item.err != nil:
			runError = errors.Join(runError, item.err)
		default:
			if reasons := productAlertEvents(&a, item.observation); len(reasons) > 0 {
				o := item.observation
				m = ProductAlertEmail{ID: alertHash(fmt.Sprintf("%s:%s:%d", a.ID, a.Consent, a.Version)), UserID: a.UserID, Email: a.Email,
					AlertID: a.ID, Consent: a.Consent, Subject: "اعلان محصول چریوا",
					Body: fmt.Sprintf("%s · %s\n\nقیمت نقدی فعلی: %.1f تومان\n%s%s\n\nتنظیم یا لغو اعلان از زنگولهٔ همان صفحه امکان‌پذیر است.", o.Name, strings.Join(reasons, " و "), float64(o.Price)/10, s.productAlertOrigin, o.URL)}
			}
		}
		if err := store.ObserveProductAlert(ctx, a, m, now); err != nil {
			runError = errors.Join(runError, err)
		}
	}
	for i := 0; i < 8; i++ {
		m, err := store.ClaimProductAlertEmail(ctx, s.clock.Now())
		if err != nil {
			return errors.Join(runError, err)
		}
		if m == nil {
			break
		}
		status := s.productAlertSender.SendProductEmail(ctx, *m)
		write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err = store.FinishProductAlertEmail(write, *m, status, s.clock.Now())
		cancel()
		if err != nil {
			return errors.Join(runError, err)
		}
	}
	return runError
}
