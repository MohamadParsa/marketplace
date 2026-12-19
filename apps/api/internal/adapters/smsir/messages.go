package smsir

import (
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"io"
	"net/http"
	"strconv"
	"time"
)

type MessageSender struct {
	APIKey string
	Client *http.Client
}

func (s *MessageSender) Deliver(ctx context.Context, m commerce.Message) backoffice.MessageResult {
	out := backoffice.MessageResult{Outcome: "unknown"}
	if m.Channel != commerce.OrderAlertSMS || s.APIKey == "" || m.SMS == nil || m.SMS.Delivery == nil || m.SMS.Delivery.TemplateID <= 0 {
		out.Outcome = "blocked"
		return out
	}
	client := s.Client
	if client == nil {
		client = New("", 0, "").client
	}
	res, e := submitVerify(ctx, client, s.APIKey, verifyRequest{
		Mobile: identity.NormalizePhone(m.Recipient), TemplateID: m.SMS.Delivery.TemplateID,
		Parameters: m.SMS.Delivery.Parameters,
	})
	if e != nil {
		return out
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		out.Outcome = "temporary"
		if n, e := strconv.Atoi(res.Header.Get("Retry-After")); e == nil && n > 0 && n <= 86400 {
			out.RetryAfter = time.Duration(n) * time.Second
		}
		return out
	}
	if res.StatusCode >= 400 && res.StatusCode < 500 {
		out.Outcome = "permanent"
		return out
	}
	if res.StatusCode != http.StatusOK {
		return out
	}
	var body verifyResponse
	b, e := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if e != nil || len(b) > maxResponseBytes || json.Unmarshal(b, &body) != nil || body.Status == nil {
		return out
	}
	if *body.Status != acceptedStatus {
		out.Outcome = "permanent"
		return out
	}
	if body.Data.MessageID <= 0 {
		return out
	}
	out.Outcome = "accepted"
	out.ProviderID = strconv.FormatInt(body.Data.MessageID, 10)
	return out
}
