package smsir

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"io"
	"net/http"
	"strconv"
	"time"
)

type MessageSender struct {
	APIKey string
	Line   int64
	Client *http.Client
}

func (s *MessageSender) Deliver(ctx context.Context, m commerce.Message) backoffice.MessageResult {
	out := backoffice.MessageResult{Outcome: "unknown"}
	if m.Channel != "sms" || s.APIKey == "" || s.Line <= 0 {
		out.Outcome = "blocked"
		return out
	}
	raw, _ := json.Marshal(map[string]any{"lineNumber": s.Line, "messageText": m.Text, "mobiles": []string{m.Recipient}})
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://api.sms.ir/v1/send/bulk", bytes.NewReader(raw))
	req.Header.Set("x-api-key", s.APIKey)
	req.Header.Set("Content-Type", "application/json")
	client := s.Client
	if client == nil {
		client = New("", 0, "").client
	}
	res, e := client.Do(req)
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
	if res.StatusCode != 200 {
		return out
	}
	var body struct {
		Status int
		Data   struct {
			MessageIDs []int64 `json:"messageIds"`
		}
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if e != nil || json.Unmarshal(b, &body) != nil {
		return out
	}
	if body.Status != 1 {
		out.Outcome = "permanent"
		return out
	}
	if len(body.Data.MessageIDs) == 0 || body.Data.MessageIDs[0] <= 0 {
		return out
	}
	out.Outcome = "accepted"
	out.ProviderID = strconv.FormatInt(body.Data.MessageIDs[0], 10)
	return out
}
