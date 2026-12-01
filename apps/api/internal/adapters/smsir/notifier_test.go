package smsir

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNotifierSendsVerifyJSON(t *testing.T) {
	for _, tc := range []struct{ configured, want string }{{"", "CODE"}, {"LOGIN_CODE", "LOGIN_CODE"}} {
		t.Run(tc.want, func(t *testing.T) {
			notifier := New("test-key", 10000, tc.configured)
			calls := 0
			notifier.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodPost || r.URL.String() != "https://api.sms.ir/v1/send/verify" {
					t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
				}
				if r.Header.Get("x-api-key") != "test-key" || r.Header.Get("Content-Type") != "application/json" {
					t.Fatal("missing API key or JSON content type")
				}
				defer r.Body.Close()
				var sent verifyRequest
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
					t.Fatal(err)
				}
				want := verifyRequest{Mobile: "09000000001", TemplateID: 10000, Parameters: []verifyParameter{{Name: tc.want, Value: "012345"}}}
				if !reflect.DeepEqual(sent, want) {
					t.Fatalf("unexpected request body: %+v", sent)
				}
				return mockResponse(http.StatusOK, `{"status":1,"message":"ok","data":{"messageId":42}}`), nil
			})
			if err := notifier.Send(context.Background(), identity.SurfaceCustomer, "+989000000001", "012345"); err != nil || calls != 1 {
				t.Fatalf("Send() = %v, requests = %d", err, calls)
			}
		})
	}
}

func TestNotifierRejectsFailureWithoutRetry(t *testing.T) {
	for _, tc := range []struct {
		name       string
		httpStatus int
		body       string
	}{
		{"provider rejection", http.StatusOK, `{"status":104,"data":{"messageId":42}}`},
		{"missing status", http.StatusOK, `{"data":{"messageId":42}}`},
		{"missing message ID", http.StatusOK, `{"status":1,"data":null}`},
		{"invalid JSON", http.StatusOK, `{"status":1`},
		{"unauthorized", http.StatusUnauthorized, `{"status":1,"data":{"messageId":42}}`},
		{"provider unavailable", http.StatusInternalServerError, ""},
		{"oversized response", http.StatusOK, `{"status":1,"data":{"messageId":42}}` + strings.Repeat(" ", maxResponseBytes)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			notifier := New("test-key", 10000, "")
			calls := 0
			notifier.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				r.Body.Close()
				return mockResponse(tc.httpStatus, tc.body), nil
			})
			if err := notifier.Send(context.Background(), identity.SurfaceCustomer, "09000000001", "012345"); !errors.Is(err, ErrProvider) || calls != 1 {
				t.Fatalf("Send() = %v, requests = %d", err, calls)
			}
		})
	}
}

func TestNotifierDoesNotForwardCredentialsOnRedirect(t *testing.T) {
	notifier := New("test-key", 10000, "")
	calls := 0
	notifier.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		r.Body.Close()
		res := mockResponse(http.StatusTemporaryRedirect, "")
		res.Header.Set("Location", "https://example.invalid/")
		return res, nil
	})
	if err := notifier.Send(context.Background(), identity.SurfaceCustomer, "09000000001", "012345"); !errors.Is(err, ErrProvider) || calls != 1 {
		t.Fatalf("Send() = %v, requests = %d", err, calls)
	}
}

func TestNotifierLogsSanitizedProviderOutcome(t *testing.T) {
	for _, tc := range []struct {
		name, outcome, code string
		httpStatus          int
		transportErr        error
	}{
		{name: "provider rejected", outcome: "failed", code: "provider.104", httpStatus: http.StatusOK},
		{name: "deadline", outcome: "unknown", code: "provider_timeout", transportErr: context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []operationlog.Event
			recorder := operationlog.New(operationlog.SinkFunc(func(e operationlog.Event) error {
				events = append(events, e)
				return nil
			}), "api", "test", "storefront")
			ctx := operationlog.WithRecorder(operationlog.WithContext(context.Background(), operationlog.ContextData{
				OperationID: "operation-1", RequestID: "request-1",
			}), recorder)
			notifier := New("PRIVATE-KEY", 10000, "")
			calls := 0
			notifier.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				r.Body.Close()
				if tc.transportErr != nil {
					return nil, tc.transportErr
				}
				return mockResponse(tc.httpStatus, `{"status":104,"message":"PRIVATE-RESPONSE"}`), nil
			})
			if err := notifier.Send(ctx, identity.SurfaceCustomer, "09000000001", "PRIVATE-OTP"); !errors.Is(err, ErrProvider) || calls != 1 {
				t.Fatalf("Send() = %v, requests = %d", err, calls)
			}
			if len(events) != 2 || events[0].Outcome != "started" {
				t.Fatalf("unexpected events: %+v", events)
			}
			event := events[1]
			if event.Provider != "smsir" || event.ProviderOperation != "otp.send" || event.Outcome != tc.outcome ||
				event.HTTPStatus != tc.httpStatus || event.ErrorCode != tc.code || event.OperationID != "operation-1" {
				t.Fatalf("unexpected final event: %+v", event)
			}
			logs, err := json.Marshal(events)
			if err != nil {
				t.Fatal(err)
			}
			for _, value := range []string{"PRIVATE-KEY", "PRIVATE-OTP", "PRIVATE-RESPONSE", "09000000001"} {
				if strings.Contains(string(logs), value) {
					t.Fatal("private provider data logged")
				}
			}
		})
	}
}

func mockResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestOTPRetriesThreeTimesWithSameCodeAndStopsOnAcceptance(t *testing.T) {
	for _, succeed := range []bool{false, true} {
		n := New("fixture", 1, "")
		calls := 0
		n.pause = func(context.Context, time.Duration) error { return nil }
		n.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			var body verifyRequest
			json.NewDecoder(r.Body).Decode(&body)
			r.Body.Close()
			if body.Parameters[0].Value != "123456" {
				t.Fatal("code changed")
			}
			if succeed && calls == 3 {
				return mockResponse(200, `{"status":1,"data":{"messageId":7}}`), nil
			}
			return mockResponse(429, ""), nil
		})
		e := n.Send(context.Background(), identity.SurfaceCustomer, "09000000001", "123456")
		if succeed && (e != nil || calls != 3) || !succeed && (e == nil || calls != 4) {
			t.Fatal(calls, e)
		}
	}
}
