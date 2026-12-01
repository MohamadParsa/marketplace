package bale

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"io"
	"net/http"
	"time"
)

type Sender struct{ Client *http.Client }

func (s *Sender) Send(ctx context.Context, token, chat, text string) backoffice.MessageResult {
	out := backoffice.MessageResult{Outcome: "unknown"}
	body, _ := json.Marshal(map[string]string{"chat_id": chat, "text": text})
	r, _ := http.NewRequestWithContext(ctx, "POST", "https://tapi.bale.ai/bot"+token+"/sendMessage", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, e := client.Do(r)
	if e != nil {
		return out
	}
	defer res.Body.Close()
	var v struct {
		OK        bool
		ErrorCode int `json:"error_code"`
		Result    struct {
			MessageID int64 `json:"message_id"`
		}
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		}
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, 65537))
	if e != nil || len(raw) > 65536 {
		return out
	}
	decodeErr := json.Unmarshal(raw, &v)
	if res.StatusCode == 429 || decodeErr == nil && v.ErrorCode == 429 {
		out.Outcome = "temporary"
		if v.Parameters.RetryAfter > 0 && v.Parameters.RetryAfter <= 86400 {
			out.RetryAfter = time.Duration(v.Parameters.RetryAfter) * time.Second
		}
		return out
	}
	if res.StatusCode >= 400 && res.StatusCode < 500 || decodeErr == nil && !v.OK && v.ErrorCode >= 400 && v.ErrorCode < 500 {
		out.Outcome = "permanent"
		return out
	}
	if res.StatusCode == 200 && decodeErr == nil && v.OK && v.Result.MessageID > 0 {
		out.Outcome = "accepted"
		out.ProviderID = fmt.Sprint(v.Result.MessageID)
	}
	return out
}
