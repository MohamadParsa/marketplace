package backoffice

import (
	"context"
	"errors"
	"fmt"
	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"sort"
	"time"
)

const MessageMaxAttempts = commerce.MessageRetries + 1

var errMessageWorkerIdle = errors.New("no message work due")

type MessageResult struct {
	Outcome, ProviderID string
	RetryAfter          time.Duration
}
type MessageSender interface {
	Deliver(context.Context, commerce.Message) MessageResult
}

type MessageView struct {
	ID               string                    `json:"id"`
	Event            string                    `json:"event"`
	SMSTemplateKey   string                    `json:"sms_template_key,omitempty"`
	Channel          string                    `json:"channel"`
	FallbackFromBale bool                      `json:"fallback_from_bale,omitempty"`
	PurchaseNumber   int64                     `json:"purchase_number"`
	Status           string                    `json:"status"`
	Attempts         int                       `json:"attempts"`
	DueAt            time.Time                 `json:"due_at"`
	History          []commerce.MessageAttempt `json:"history"`
}

func (s *Service) ReadMessages(ctx context.Context, a identity.User) ([]MessageView, error) {
	if a.Surface != identity.SurfaceBackoffice {
		return nil, ErrForbidden
	}
	w, e := s.snapshotWithoutBannerMedia(ctx)
	if e != nil {
		return nil, e
	}
	a, e = currentActor(w, a)
	if e != nil || a.Role != identity.RoleSuperAdmin {
		return nil, ErrForbidden
	}
	result := []MessageView{}
	if w.Commerce == nil {
		return result, nil
	}
	for i := len(w.Commerce.Messages) - 1; i >= 0 && len(result) < 200; i-- {
		m := w.Commerce.Messages[i]
		var templateKey string
		if m.SMS != nil {
			templateKey = m.SMS.TemplateKey
		}
		result = append(result, MessageView{ID: m.ID, Event: m.Event, SMSTemplateKey: templateKey, Channel: m.Channel, FallbackFromBale: m.FallbackFromBale,
			PurchaseNumber: m.PurchaseNumber, Status: m.Status, Attempts: m.Attempts, DueAt: m.DueAt, History: m.History})
	}
	if source, ok := s.repository.(interface {
		ProductAlertMessageViews(context.Context) ([]MessageView, error)
	}); ok {
		mail, err := source.ProductAlertMessageViews(ctx)
		if err != nil {
			return nil, err
		}
		if len(mail) > 0 {
			result = append(result, mail...)
			sort.SliceStable(result, func(i, j int) bool { return result[i].DueAt.After(result[j].DueAt) })
			result = result[:min(len(result), 200)]
		}
	}
	return result, nil
}
func messageEventIDs(w Workspace) map[string]bool {
	ids := map[string]bool{}
	for _, c := range w.Cases {
		ids["case:"+c.ID] = true
	}
	if w.Commerce != nil {
		for _, p := range w.Commerce.Purchases {
			for _, e := range p.Events {
				ids[e.ID] = true
			}
		}
	}
	return ids
}
func enqueueMessage(w *Workspace, m commerce.Message) {
	for _, old := range w.Commerce.Messages {
		if old.ID == m.ID {
			return
		}
	}
	m.Status = "pending"
	if m.Channel == commerce.OrderAlertSMS && m.SMS != nil && orderSMSBinding(storedOrderSMSTemplates(*w), m.SMS.TemplateKey).TemplateID == 0 {
		m.Status = commerce.MessageAwaitingSMSTemplate
	}
	m.DueAt = m.CreatedAt
	m.History = []commerce.MessageAttempt{}
	w.Commerce.Messages = append(w.Commerce.Messages, m)
}
func enqueueCommerceMessages(w *Workspace, before map[string]bool, now time.Time) {
	c := w.Commerce
	if c == nil {
		return
	}
	enqueueCaseMessages(w, before, now)
	for _, p := range c.Purchases {
		for _, event := range p.Events {
			if event.ID == "" || before[event.ID] {
				continue
			}
			if isLocalPaymentTestPurchase(c, &p) {
				break
			}
			storeID := ""
			for _, o := range w.Orders {
				if o.ID == event.OrderID {
					storeID = o.StoreID
				}
			}
			enqueueBaleEvent(w, p, event.ID, event.Action, storeID, now)
			enqueueCustomerOrderSMS(w, p, event, now)
			enqueueSellerOrderAlerts(w, p, event, now)
		}
	}
}

var customerOrderSMS = map[string]string{
	"order.accepted":                "سفارش ثبت شد",
	"order.paid":                    "پرداخت سفارش تأیید شد",
	"order.payment-declined":        "پرداخت تأیید نشد. وضعیت و امکان پرداخت دوباره در حساب کاربری شماست",
	"order.cancelled":               "سفارش لغو شد",
	"order.reconfirmation-required": "شرایط جدید سفارش نیاز به تأیید شما دارد",
	"reservation.expired":           "مهلت رزرو سفارش پایان یافت",
	"deposit.approved":              "رسید واریز تأیید شد",
	"deposit.rejected":              "رسید واریز تأیید نشد",
	"fulfillment.start":             "پردازش مرسوله آغاز شد",
	"fulfillment.supply":            "اقلام مرسوله تأمین شدند",
	"fulfillment.pack":              "مرسوله در حال بسته‌بندی است",
	"fulfillment.ship":              "مرسوله ارسال شد",
	"fulfillment.deliver":           "تحویل مرسوله ثبت شد",
	"fulfillment.items-cancelled":   "لغو اقلام سفارش ثبت شد",
	"supply.exception":              "تأمین اقلام سفارش نیاز به پیگیری دارد",
	"request.created":               "درخواست مربوط به سفارش ثبت شد",
	"request.approve":               "درخواست سفارش تأیید شد",
	"request.reject":                "درخواست سفارش تأیید نشد",
	"request.receive":               "دریافت کالای برگشتی ثبت شد",
	"request.inspect":               "نتیجهٔ بررسی کالای برگشتی ثبت شد",
	"return.receive":                "دریافت کالای برگشتی ثبت شد",
	"return.inspect":                "نتیجهٔ بررسی کالای برگشتی ثبت شد",
	"return.replace":                "سفارش جایگزین ثبت شد",
	"return.seller-replace":         "ارسال کالای جایگزین ثبت شد",
	"return.seller-refund":          "فروشنده بازپرداخت را ثبت کرد",
	"refund.wallet":                 "بازپرداخت به کیف پول ثبت شد",
	"refund.bank":                   "درخواست بازپرداخت بانکی ثبت شد",
	"refund.bank-completed":         "بازپرداخت بانکی ثبت شد",
	"refund.bank-rejected":          "درخواست بازپرداخت بانکی تأیید نشد",
}

func enqueueCustomerOrderSMS(w *Workspace, p commerce.Purchase, event commerce.OrderEvent, now time.Time) {
	label := customerOrderSMS[event.Action]
	if label == "" || event.ID == "" || isLocalPaymentTestPurchase(w.Commerce, &p) {
		return
	}
	for _, u := range w.Users {
		if u.ID == p.UserID && u.Active && u.Phone != "" {
			snapshot := orderSMSSnapshot(event.Action, orderSMSFields(*w, p, event, u))
			enqueueMessage(w, commerce.Message{ID: hashToken(event.ID + ":sms:" + u.ID), Event: event.Action, PurchaseNumber: p.Number, Channel: commerce.OrderAlertSMS, Recipient: u.Phone, RecipientUserID: u.ID, SMS: snapshot, CreatedAt: now})
			return
		}
	}
}

// RunMessageWorkerOnce reserves a bounded batch through the repository's atomic
// update; network I/O is outside that transaction. Two app processes share leases.
func (s *Service) RunMessageWorkerOnce(ctx context.Context, sender MessageSender) (int, error) {
	count := 0
	schedule, hasSchedule := s.repository.(interface {
		MessageDeliveryDue(context.Context, time.Time) (bool, error)
	})
	for count < 20 && ctx.Err() == nil {
		if hasSchedule {
			due, err := schedule.MessageDeliveryDue(ctx, s.clock.Now())
			if err != nil || !due {
				return count, err
			}
		}
		var chosen *commerce.Message
		lease, e := s.identifiers.Token()
		if e != nil {
			return count, e
		}
		now := s.clock.Now()
		e = s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
			if w.Commerce == nil {
				return errMessageWorkerIdle
			}
			changed := false
			templates := storedOrderSMSTemplates(*w)
			for i := range w.Commerce.Messages {
				m := &w.Commerce.Messages[i]
				if m.Status == "sending" && !now.Before(m.LeaseUntil) {
					m.Status = "unknown"
					changed = true
					m.History = append(m.History, commerce.MessageAttempt{At: now, Outcome: "unknown"})
				}
				if chosen != nil || (m.Status != "pending" && m.Status != "retry") || now.Before(m.DueAt) || m.Attempts >= MessageMaxAttempts {
					continue
				}
				if m.RecipientUserID != "" {
					active := false
					for _, u := range w.Users {
						if u.ID != m.RecipientUserID || !u.Active {
							continue
						}
						phone := u.Phone
						if m.StoreOrderAlert {
							phone = identity.NormalizePhone(phone)
						}
						active = phone == m.Recipient && (m.StoreID == "" || storeOrderAlertMaySend(*w, *m, u))
						break
					}
					if active && m.StoreID != "" {
						active = false
						for _, member := range w.StoreMemberships {
							if member.UserID == m.RecipientUserID && member.StoreID == m.StoreID {
								active = true
							}
						}
					}
					if !active {
						m.Status = "cancelled"
						changed = true
						continue
					}
				}
				var delivery *commerce.SMSDelivery
				if m.Channel == commerce.OrderAlertSMS {
					if m.SMS == nil {
						m.Status = "cancelled"
						m.History = append(m.History, commerce.MessageAttempt{At: now, Outcome: "legacy-sms-format"})
						changed = true
						continue
					}
					delivery = orderSMSDelivery(templates, m.SMS)
					if delivery == nil {
						m.Status = commerce.MessageAwaitingSMSTemplate
						changed = true
						continue
					}
				}
				m.Status = "sending"
				m.Attempts++
				m.Lease = lease
				m.LeaseUntil = now.Add(time.Minute)
				v := *m
				if delivery != nil {
					sms := *m.SMS
					sms.Delivery = delivery
					v.SMS = &sms
				}
				chosen = &v
				changed = true
			}
			if !changed {
				return errMessageWorkerIdle
			}
			return nil
		})
		if errors.Is(e, errMessageWorkerIdle) {
			return count, nil
		}
		if e != nil {
			return count, e
		}
		if chosen == nil {
			return count, nil
		}
		sendCtx, cancel := context.WithTimeout(s.observeContext(ctx), 15*time.Second)
		finish := operationlog.BeginExternal(sendCtx, chosen.Channel, "message.send", chosen.Attempts)
		result := sender.Deliver(sendCtx, *chosen)
		cancel()
		outcome := result.Outcome
		if outcome != "accepted" && outcome != "temporary" && outcome != "permanent" && outcome != "blocked" && outcome != "cancelled" {
			outcome = "unknown"
		}
		var sendErr error
		if outcome != "accepted" {
			sendErr = fmt.Errorf("message_%s", outcome)
		}
		finish(0, outcome, sendErr)
		// Finalize even if the request context was cancelled; a stale lease may never
		// overwrite a result finalized by another worker.
		saveCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		e = s.updateWithoutBannerMedia(saveCtx, func(w *Workspace) error {
			for i := range w.Commerce.Messages {
				m := &w.Commerce.Messages[i]
				if m.ID != chosen.ID || m.Lease != lease || m.Status != "sending" {
					continue
				}
				m.History = append(m.History, commerce.MessageAttempt{At: s.clock.Now(), Outcome: outcome, ProviderID: result.ProviderID})
				m.Lease = ""
				m.Status = outcome
				if outcome == "cancelled" {
					m.Attempts--
				}
				if outcome == "accepted" {
					m.Status = "sent"
				}
				if outcome == "temporary" {
					m.Status = "failed"
					if m.Attempts < MessageMaxAttempts {
						m.Status = "retry"
						delay := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}[m.Attempts-1]
						if result.RetryAfter > delay {
							delay = result.RetryAfter
						}
						m.DueAt = s.clock.Now().Add(delay)
					}
				}
				if outcome == "permanent" {
					m.Status = "failed"
				}
				if outcome == "blocked" {
					m.Status = "retry"
					m.Attempts--
					m.DueAt = s.clock.Now().Add(5 * time.Minute)
					m.History = m.History[:len(m.History)-1]
				}
			}
			return nil
		})
		stop()
		if e != nil {
			return count, e
		}
		count++
	}
	return count, ctx.Err()
}

// A retry command never claims external delivery merely by updating a flag.
func retryLegacyNotification() error { return ErrConflict }
