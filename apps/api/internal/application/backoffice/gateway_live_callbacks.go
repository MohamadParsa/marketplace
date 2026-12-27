package backoffice

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type DigipayLiveCallback struct {
	Amount      string
	ProviderID  string
	Tracking    string
	Type        string
	Result      string
	EmptyReturn bool
}

func liveCallbackHostMatches(callback, host string) bool {
	u, err := url.Parse(callback)
	return err == nil && host != "" && strings.EqualFold(u.Host, host)
}

func (s *Service) RecordDigipayLiveCallback(ctx context.Context, id, host string, input DigipayLiveCallback) (GatewayReturn, error) {
	return s.completeGatewayPayment(ctx, digipayProvider, id, "", &input, nil, host)
}

func (s *Service) RecordCarbonCallback(ctx context.Context, id, token, status, host string) (GatewayReturn, error) {
	return s.completeGatewayPayment(ctx, carbonProvider, id, token, nil, &status, host)
}

func recordDigipayLiveCallback(g *commerce.GatewayAttempt, a *commerce.PaymentAttempt, input DigipayLiveCallback, ret *GatewayReturn, now time.Time) bool {
	// A malformed callback must not supersede a prior queued verification.
	if g.TrackingCode != "" && (input.EmptyReturn || input.Result != "SUCCESS" || input.Tracking != g.TrackingCode) {
		return false
	}
	method := http.MethodPost
	if input.EmptyReturn {
		method = http.MethodGet
	}
	call := gatewayCall("callback", method, DigipayCallbackPath, nil)
	detail := map[string]any{"result": "unknown"}
	customerMessage := ""
	verify := false
	outcome := "verification-error"
	if input.EmptyReturn {
		detail["result"] = "empty"
		customerMessage = "از دیجی‌پی بدون تأیید پرداخت برگشتید."
		outcome = "cancelled"
	} else {
		amount, amountErr := strconv.ParseInt(input.Amount, 10, 64)
		if amountErr == nil {
			detail["amount"] = amount
		}
		if digipayIdentifier.MatchString(input.ProviderID) {
			detail["providerId"] = input.ProviderID
		}
		if digipayIdentifier.MatchString(input.Tracking) {
			detail["trackingCode"] = input.Tracking
		}
		if n, err := strconv.Atoi(input.Type); err == nil {
			detail["type"] = n
		}
		switch {
		case input.Result == "FAILURE":
			detail["result"] = "FAILURE"
			customerMessage = "دیجی‌پی نتیجهٔ پرداخت را ناموفق اعلام کرد (کد FAILURE)."
			outcome = "failed"
		case input.Result == "SUCCESS":
			detail["result"] = "SUCCESS"
			switch {
			case input.Type != "5":
				customerMessage = "در صفحهٔ دیجی‌پی طرح دیگری انتخاب شده است. این آزمون واقعی فقط طرح وام را تأیید می‌کند."
			case amountErr != nil || amount != g.ProviderAmount || input.ProviderID != g.RequestToken || !digipayIdentifier.MatchString(input.Tracking):
				customerMessage = "شناسه یا مبلغ پاسخ دیجی‌پی با سفارش مطابقت ندارد."
			default:
				verify = true
			}
		default:
			customerMessage = "دیجی‌پی نتیجهٔ معتبری برای این پرداخت برنگرداند."
		}
	}
	call.CustomerMessage = customerMessage
	recordGatewayReply(&call, detail, customerMessage, "")
	appendGatewayCall(g, call)
	if verify {
		return true
	}
	ret.Outcome = outcome
	if a.Status != "cancelled" && g.VerifyStartedAt == nil && outcome != "cancelled" {
		a.Status, a.FailureCode = "gateway-error", "gateway_callback_invalid"
		if outcome == "failed" {
			a.Status, a.FailureCode = "failed", "gateway_payment_declined"
		}
		a.UpdatedAt = now
	}
	return false
}

func (s *Service) RecordZibalBrowserReturn(ctx context.Context, id, track, status, success string) {
	_ = s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		a := gatewayAttempt(commerceState(w), id)
		if a == nil || a.Gateway.Provider != "zibal" || track != a.Gateway.ResponseToken || track == "" || a.Gateway.VerifiedAt != nil {
			return nil
		}
		call := gatewayCall("callback", http.MethodGet, ZibalCallbackPath, nil)
		meta := map[string]any{"trackId": track}
		if n, e := strconv.Atoi(status); e == nil {
			meta["status"] = n
		}
		if success == "0" || success == "1" {
			meta["success"] = success
		}
		recordGatewayReply(&call, meta, "اطلاعات بازگشت مرورگر؛ نتیجهٔ نهایی فقط از تأیید سمت سرور خوانده می‌شود.", "")
		appendGatewayCall(a.Gateway, call)
		return nil
	})
}
