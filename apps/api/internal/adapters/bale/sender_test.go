package bale

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestBaleUsesRegularBotAPIAndSafeDeliveryOutcomes(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{{200, "{\"ok\":true,\"result\":{\"message_id\":7}}", "accepted"}, {429, "{\"ok\":false,\"parameters\":{\"retry_after\":123}}", "temporary"}, {403, "{\"ok\":false}", "permanent"}, {500, "", "unknown"}, {200, "broken", "unknown"}} {
		s := &Sender{Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://tapi.bale.ai/bot12345:fixture/sendMessage" {
				t.Fatal("wrong bot API")
			}
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			r.Body.Close()
			if body["chat_id"] != "-100" || body["text"] != "fixture" {
				t.Fatal(body)
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
		})}}
		got := s.Send(context.Background(), "12345:fixture", "-100", "fixture")
		if got.Outcome != tc.want {
			t.Fatal(got, tc)
		}
	}
}
