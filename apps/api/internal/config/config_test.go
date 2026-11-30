package config

import "testing"

func TestLoadSMSIROTPConfiguration(t *testing.T) {
	t.Setenv("SMS_IR_OTP_PARAMETER", " LOGIN_CODE ")
	for _, tc := range []struct {
		name       string
		apiKey     string
		templateID string
		wantID     int32
		enabled    bool
	}{
		{"valid", " test-key ", " 2147483647 ", 2147483647, true},
		{"missing key", "", "10000", 10000, false},
		{"missing template", "test-key", "", 0, false},
		{"zero template", "test-key", "0", 0, false},
		{"negative template", "test-key", "-1", 0, false},
		{"nonnumeric template", "test-key", "login", 0, false},
		{"template overflow", "test-key", "2147483648", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SMS_IR_API_KEY", tc.apiKey)
			t.Setenv("SMS_IR_TEMPLATE_ID", tc.templateID)
			cfg := Load()
			if cfg.SMSIRTemplateID != tc.wantID || cfg.HasSMSIROTP() != tc.enabled || cfg.SMSIROTPParameter != "LOGIN_CODE" {
				t.Fatalf("template ID = %d, enabled = %t, parameter = %q", cfg.SMSIRTemplateID, cfg.HasSMSIROTP(), cfg.SMSIROTPParameter)
			}
			if tc.enabled && cfg.SMSIRAPIKey != "test-key" {
				t.Fatal("API key was not trimmed")
			}
		})
	}
}
