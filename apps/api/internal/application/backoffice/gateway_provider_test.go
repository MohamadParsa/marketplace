package backoffice

import (
	"encoding/json"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

func TestVerifiedZibalSandboxWithoutBankReference(t *testing.T) {
	a := &commerce.GatewayAttempt{RequestToken: "fixture-order", ResponseToken: "4955775075", ProviderAmount: 78300000}
	test := gatewayConnection{Environment: "sandbox", Merchant: "zibal"}
	real := gatewayConnection{Environment: "production", Merchant: "fixture-merchant"}
	for _, missing := range []json.Number{"", "0"} {
		reply := zibalReply{Result: 100, Status: 1, OrderID: a.RequestToken, Amount: a.ProviderAmount, Reference: missing}
		if got := zibalVerifiedReference(test, a, reply); got != a.ResponseToken {
			t.Fatal("verified sandbox payment lost its tracking reference")
		}
		if got := zibalVerifiedReference(real, a, reply); got != "" {
			t.Fatal("live payment accepted without bank reference")
		}
		reply.Amount++
		if got := zibalVerifiedReference(test, a, reply); got != "" {
			t.Fatal("sandbox fallback bypassed amount comparison")
		}
		reply.Amount--
		reply.OrderID = "different-order"
		if got := zibalVerifiedReference(test, a, reply); got != "" {
			t.Fatal("sandbox fallback bypassed order comparison")
		}
	}
}

func TestGatewayCallbackUsesOnlyTrustedLoopbackAlias(t *testing.T) {
	s := &Service{}
	if err := s.ConfigureGatewayCallbackBase("http://localhost:5197", true); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ host, want string }{
		{"127.0.0.1:5197", "http://127.0.0.1:5197"},
		{"localhost:5197", "http://localhost:5197"},
		{"127.0.0.1:8098", "http://localhost:5197"},
		{"unexpected.example:5197", "http://localhost:5197"},
	} {
		got, err := s.gatewayCallbackForRequest("zibal", tc.host)
		if err != nil || got != tc.want+ZibalCallbackPath {
			t.Fatalf("host %s resolved to %s: %v", tc.host, got, err)
		}
	}
	if err := s.ConfigureGatewayCallbackBase("https://store.example", false); err != nil {
		t.Fatal(err)
	}
	got, err := s.gatewayCallbackForRequest("zibal", "127.0.0.1:5197")
	if err != nil || got != "https://store.example"+ZibalCallbackPath || !s.GatewaySessionCookieSecure("127.0.0.1:5197") {
		t.Fatal("production used request host or an unsecured cookie")
	}
}
