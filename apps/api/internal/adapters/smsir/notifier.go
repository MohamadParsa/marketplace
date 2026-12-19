package smsir

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const (
	verifyEndpoint   = "https://api.sms.ir/v1/send/verify"
	acceptedStatus   = 1
	maxResponseBytes = 64 << 10
)

var ErrProvider = identity.ErrOTPProviderUnavailable

type Notifier struct {
	apiKey        string
	templateID    int32
	parameterName string
	pause         func(context.Context, time.Duration) error
	client        *http.Client
}

func New(apiKey string, templateID int32, parameterName string) *Notifier {
	if parameterName == "" {
		parameterName = "CODE"
	}
	return &Notifier{
		apiKey:        apiKey,
		templateID:    templateID,
		parameterName: parameterName,
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type verifyParameter = commerce.SMSValue

type verifyRequest struct {
	Mobile     string            `json:"mobile"`
	TemplateID int32             `json:"templateId"`
	Parameters []verifyParameter `json:"parameters"`
}

type verifyResponse struct {
	Status *int `json:"status"`
	Data   struct {
		MessageID int64 `json:"messageId"`
	} `json:"data"`
}

func (n *Notifier) Send(ctx context.Context, _ identity.Surface, phone, code string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for attempt := 1; attempt <= commerce.MessageRetries+1; attempt++ {
		finish := operationlog.BeginExternal(ctx, "smsir", "otp.send", attempt)
		status, providerCode, err := n.sendVerify(ctx, phone, code)
		finish(status, providerCode, err)
		if err == nil {
			return nil
		}
		// Only an explicit rate rejection is known not to have accepted a message.
		// Timeouts/5xx/invalid responses may have been accepted: never resend blindly.
		if status != http.StatusTooManyRequests || attempt == commerce.MessageRetries+1 {
			return ErrProvider
		}
		delay := time.Duration(1<<(attempt-1)) * time.Second
		if seconds, e := strconv.Atoi(strings.TrimPrefix(providerCode, "retry_after.")); e == nil && seconds > 0 {
			delay = time.Duration(seconds) * time.Second
		}
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= delay {
			return ErrProvider
		}
		if n.pause != nil {
			if n.pause(ctx, delay) != nil {
				return ErrProvider
			}
		} else {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ErrProvider
			case <-timer.C:
			}
		}
	}
	return ErrProvider
}

func submitVerify(ctx context.Context, client *http.Client, key string, payload verifyRequest) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, verifyEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("x-api-key", key)
	return client.Do(request)
}

func (n *Notifier) sendVerify(ctx context.Context, phone, code string) (int, string, error) {
	response, err := submitVerify(ctx, n.client, n.apiKey, verifyRequest{
		Mobile: identity.NormalizePhone(phone), TemplateID: n.templateID,
		Parameters: []verifyParameter{{Name: n.parameterName, Value: code}},
	})
	if err != nil {
		return 0, "", err
	}
	defer response.Body.Close()
	httpStatus := response.StatusCode
	if httpStatus != http.StatusOK {
		if httpStatus == 429 {
			if seconds, e := strconv.Atoi(response.Header.Get("Retry-After")); e == nil && seconds > 0 && seconds <= 86400 {
				return httpStatus, "retry_after." + strconv.Itoa(seconds), ErrProvider
			}
		}
		return httpStatus, "", ErrProvider
	}
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return httpStatus, "", err
	}
	var result verifyResponse
	if len(responseBody) > maxResponseBytes || json.Unmarshal(responseBody, &result) != nil || result.Status == nil {
		return httpStatus, "invalid_response", ErrProvider
	}
	if *result.Status != acceptedStatus {
		return httpStatus, "provider." + strconv.Itoa(*result.Status), ErrProvider
	}
	if result.Data.MessageID < 1 {
		return httpStatus, "invalid_response", ErrProvider
	}
	return httpStatus, "", nil
}
