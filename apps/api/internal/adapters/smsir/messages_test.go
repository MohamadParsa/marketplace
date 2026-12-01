package smsir

import (
	"context"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"net/http"
	"testing"
)

func TestQueuedSMSUsesConfiguredLineAndTracksUnknown(t *testing.T) {
	for _, tc := range []struct {
		status        int
		body, outcome string
	}{{200, "{\"status\":1,\"data\":{\"messageIds\":[7]}}", "accepted"}, {429, "", "temporary"}, {401, "", "permanent"}, {500, "", "unknown"}, {200, "invalid", "unknown"}} {
		sender := &MessageSender{APIKey: "fixture", Line: 300000, Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://api.sms.ir/v1/send/bulk" || r.Header.Get("x-api-key") != "fixture" {
				t.Fatal("destination")
			}
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			r.Body.Close()
			if body["lineNumber"] != float64(300000) || body["messageText"] != "fixture-message" {
				t.Fatal(body)
			}
			return mockResponse(tc.status, tc.body), nil
		})}}
		got := sender.Deliver(context.Background(), commerce.Message{Channel: "sms", Recipient: "09000000001", Text: "fixture-message"})
		if got.Outcome != tc.outcome {
			t.Fatal(got, tc)
		}
	}
}
