package backoffice

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const smsAPIKeySecret = "sms-ir-api-key"

var smsOTPParameter = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

type SMSRuntime struct {
	APIKey            string `json:"-"`
	TemplateID        int32
	OTPParameter      string
	TransactionalLine int64
}

func (cfg SMSRuntime) OTPConfigured() bool {
	return cfg.APIKey != "" && cfg.TemplateID > 0
}

func (cfg SMSRuntime) OrdersConfigured() bool {
	return cfg.APIKey != "" && cfg.TransactionalLine > 0
}

type SMSSettingsInput struct {
	Version           int    `json:"version"`
	APIKey            string `json:"api_key,omitempty"`
	TemplateID        string `json:"template_id"`
	OTPParameter      string `json:"otp_parameter"`
	TransactionalLine string `json:"transactional_line"`
}

type SMSSettingsView struct {
	Version             int    `json:"version"`
	TemplateID          string `json:"template_id"`
	OTPParameter        string `json:"otp_parameter"`
	TransactionalLine   string `json:"transactional_line"`
	OTPConfigured       bool   `json:"otp_configured"`
	OrdersConfigured    bool   `json:"orders_configured"`
	CredentialsWritable bool   `json:"credentials_writable"`
	FromPanel           bool   `json:"from_panel"`
}

type SMSSettingsEditorView struct {
	SMSSettingsView
	APIKey              string `json:"api_key,omitempty"`
	CredentialReadError bool   `json:"credential_read_error,omitempty"`
}

func (s *Service) ConfigureSMS(defaults SMSRuntime) {
	defaults.APIKey = strings.TrimSpace(defaults.APIKey)
	defaults.OTPParameter = strings.TrimSpace(defaults.OTPParameter)
	if defaults.OTPParameter == "" {
		defaults.OTPParameter = "CODE"
	}
	s.smsEnv = defaults
}

func smsSettings(w Workspace) *commerce.SMSSettings {
	if w.Commerce == nil || w.Commerce.Integrations == nil {
		return nil
	}
	return w.Commerce.Integrations.SMS
}

func (s *Service) resolveSMSRuntime(stored *commerce.SMSSettings) (SMSRuntime, error) {
	if stored == nil {
		return s.smsEnv, nil
	}
	key, err := s.openIntegrationSecret(smsAPIKeySecret, stored.EncryptedAPIKey)
	return SMSRuntime{
		APIKey: key, TemplateID: stored.TemplateID,
		OTPParameter: stored.OTPParameter, TransactionalLine: stored.TransactionalLine,
	}, err
}

func (s *Service) ReadSMSRuntime(ctx context.Context) (SMSRuntime, error) {
	if repo, ok := s.repository.(interface {
		SMSSettingsSnapshot(context.Context) (*commerce.SMSSettings, error)
	}); ok {
		v, err := repo.SMSSettingsSnapshot(ctx)
		if err != nil {
			return SMSRuntime{}, err
		}
		return s.resolveSMSRuntime(v)
	}
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return SMSRuntime{}, err
	}
	return s.resolveSMSRuntime(smsSettings(w))
}

func (s *Service) smsSettingsView(stored *commerce.SMSSettings, runtime SMSRuntime) SMSSettingsView {
	view := SMSSettingsView{
		OTPParameter: runtime.OTPParameter, CredentialsWritable: s.gatewayCipher != nil,
		OTPConfigured: runtime.OTPConfigured(), OrdersConfigured: runtime.OrdersConfigured(),
	}
	if runtime.TemplateID > 0 {
		view.TemplateID = strconv.FormatInt(int64(runtime.TemplateID), 10)
	}
	if runtime.TransactionalLine > 0 {
		view.TransactionalLine = strconv.FormatInt(runtime.TransactionalLine, 10)
	}
	if stored != nil {
		view.Version = stored.Version
		view.FromPanel = true
	}
	return view
}

func (s *Service) ReadSMSSettings(ctx context.Context, a identity.User) (SMSSettingsEditorView, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return SMSSettingsEditorView{}, err
	}
	if err = integrationAdmin(w, a); err != nil {
		return SMSSettingsEditorView{}, err
	}
	stored := smsSettings(w)
	runtime, readErr := s.resolveSMSRuntime(stored)
	return SMSSettingsEditorView{
		SMSSettingsView: s.smsSettingsView(stored, runtime),
		APIKey:          runtime.APIKey, CredentialReadError: readErr != nil,
	}, nil
}

func (s *Service) SaveSMSSettings(ctx context.Context, a identity.User, in SMSSettingsInput, key string) (json.RawMessage, error) {
	return s.mutateCommerceState(ctx, "sms-settings:"+a.ID, key, in, func(w Workspace) error {
		return integrationAdmin(w, a)
	}, func(w *Workspace, id string, now time.Time) (any, error) {
		stored := smsSettings(*w)
		version := 0
		if stored != nil {
			version = stored.Version
		}
		if version != in.Version {
			return nil, ErrConflict
		}
		templateID, err := strconv.ParseUint(normalizeDigits(in.TemplateID), 10, 31)
		if err != nil || templateID == 0 {
			return nil, ErrInvalid
		}
		parameter := strings.TrimSpace(in.OTPParameter)
		if !smsOTPParameter.MatchString(parameter) {
			return nil, ErrInvalid
		}
		var line int64
		if value := normalizeDigits(in.TransactionalLine); value != "" {
			n, err := strconv.ParseUint(value, 10, 63)
			if err != nil || n == 0 {
				return nil, ErrInvalid
			}
			line = int64(n)
		}
		previous, readErr := s.resolveSMSRuntime(stored)
		apiKey := strings.TrimSpace(in.APIKey)
		if apiKey == "" {
			if readErr != nil {
				return nil, readErr
			}
			apiKey = previous.APIKey
		}
		if apiKey == "" || len(apiKey) > 512 || strings.ContainsFunc(apiKey, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) {
			return nil, ErrInvalid
		}
		runtime := SMSRuntime{APIKey: apiKey, TemplateID: int32(templateID), OTPParameter: parameter, TransactionalLine: line}
		if stored != nil && previous == runtime {
			return s.smsSettingsView(stored, runtime), nil
		}
		var encrypted string
		if stored != nil && readErr == nil && previous.APIKey == apiKey {
			encrypted = stored.EncryptedAPIKey
		} else {
			encrypted, err = s.sealIntegrationSecret(smsAPIKeySecret, apiKey)
			if err != nil {
				return nil, err
			}
		}
		next := &commerce.SMSSettings{
			Version: version + 1, EncryptedAPIKey: encrypted, TemplateID: runtime.TemplateID,
			OTPParameter: parameter, TransactionalLine: line,
		}
		integrations(w).SMS = next
		w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "integrations.sms.settings", At: now})
		return s.smsSettingsView(next, runtime), nil
	}, nil, false)
}
