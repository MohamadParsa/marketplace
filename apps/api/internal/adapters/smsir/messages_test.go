package smsir

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestQueuedSMSUsesVerifyTemplateAndTracksUnknown(t *testing.T) {
	for _, tc := range []struct {
		status                    int
		body, outcome, providerID string
	}{
		{200, `{"status":1,"data":{"messageId":2147483648}}`, "accepted", "2147483648"},
		{429, "", "temporary", ""},
		{401, "", "permanent", ""},
		{500, "", "unknown", ""},
		{200, "invalid", "unknown", ""},
		{200, `{"data":{"messageId":7}}`, "unknown", ""},
		{200, `{"status":113}`, "permanent", ""},
	} {
		parameters := []commerce.SMSValue{{Name: "ORDERID", Value: "1042"}}
		sender := &MessageSender{APIKey: "fixture", Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != verifyEndpoint || r.Header.Get("x-api-key") != "fixture" || r.Method != http.MethodPost {
				t.Fatal("destination")
			}
			defer r.Body.Close()
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 3 ||
				string(body["mobile"]) != `"09000000001"` || string(body["templateId"]) != "32" ||
				string(body["parameters"]) != `[{"name":"ORDERID","value":"1042"}]` {
				t.Fatalf("unexpected Verify request: %s (%v)", body, err)
			}
			return mockResponse(tc.status, tc.body), nil
		})}}
		got := sender.Deliver(context.Background(), commerce.Message{
			Channel: commerce.OrderAlertSMS, Recipient: "09000000001",
			SMS: &commerce.OrderSMSMessage{Delivery: &commerce.SMSDelivery{TemplateID: 32, Parameters: parameters}},
		})
		if got.Outcome != tc.outcome || got.ProviderID != tc.providerID {
			t.Fatal(got, tc)
		}
	}
}
