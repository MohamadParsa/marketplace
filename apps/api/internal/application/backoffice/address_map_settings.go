package backoffice

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const (
	mapDefaultLimit = 1000
	mapMaxLimit     = 100_000
	mapWebSecret    = "neshan-web"
	mapAPISecret    = "neshan-service"
)

type AddressMapRuntime struct {
	WebKey     string `json:"-"`
	ServiceKey string `json:"-"`
	DailyLimit int    `json:"-"`
}

func (v AddressMapRuntime) Enabled() bool {
	return v.WebKey != "" && v.ServiceKey != ""
}

type AddressMapSettingsInput struct {
	Version         int    `json:"version"`
	Enabled         bool   `json:"enabled"`
	DailyLimit      int    `json:"daily_limit"`
	WebKey          string `json:"web_key,omitempty"`
	ServiceKey      string `json:"service_key,omitempty"`
	ClearWebKey     bool   `json:"clear_web_key,omitempty"`
	ClearServiceKey bool   `json:"clear_service_key,omitempty"`
}

type AddressMapSettingsView struct {
	Version             int    `json:"version"`
	Enabled             bool   `json:"enabled"`
	Ready               bool   `json:"ready"`
	DailyLimit          int    `json:"daily_limit"`
	WebKeySource        string `json:"web_key_source"`
	ServiceKeySource    string `json:"service_key_source"`
	CredentialsWritable bool   `json:"credentials_writable"`
}

type AddressMapSettingsEditorView struct {
	AddressMapSettingsView
	WebKey              string `json:"web_key,omitempty"`
	ServiceKey          string `json:"service_key,omitempty"`
	CredentialReadError bool   `json:"credential_read_error,omitempty"`
}

func (s *Service) ConfigureAddressMap(webKey, serviceKey string, dailyLimit int) {
	if dailyLimit < 1 || dailyLimit > mapMaxLimit {
		dailyLimit = mapDefaultLimit
	}
	s.addressMapEnv = AddressMapRuntime{strings.TrimSpace(webKey), strings.TrimSpace(serviceKey), dailyLimit}
}

func (s *Service) currentAddressMap(w Workspace) commerce.AddressMapSettings {
	if w.Commerce != nil && w.Commerce.AddressMapSettings != nil {
		return *w.Commerce.AddressMapSettings
	}
	limit := s.addressMapEnv.DailyLimit
	if limit == 0 {
		limit = mapDefaultLimit
	}
	return commerce.AddressMapSettings{Enabled: s.addressMapEnv.Enabled(), DailyLimit: limit}
}

func (s *Service) resolveMapKeys(v commerce.AddressMapSettings) (AddressMapRuntime, error) {
	web, api := s.addressMapEnv.WebKey, s.addressMapEnv.ServiceKey
	if v.WebKey != nil {
		key, err := s.openIntegrationSecret(mapWebSecret, *v.WebKey)
		if err != nil {
			return AddressMapRuntime{}, err
		}
		web = key
	}
	if v.ServiceKey != nil {
		key, err := s.openIntegrationSecret(mapAPISecret, *v.ServiceKey)
		if err != nil {
			return AddressMapRuntime{}, err
		}
		api = key
	}
	return AddressMapRuntime{web, api, v.DailyLimit}, nil
}

func (s *Service) ReadAddressMapRuntime(ctx context.Context) (AddressMapRuntime, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return AddressMapRuntime{}, err
	}
	v := s.currentAddressMap(w)
	if !v.Enabled {
		return AddressMapRuntime{}, nil
	}
	return s.resolveMapKeys(v)
}

func mapKeySource(stored *string, fallback string) string {
	switch {
	case stored != nil && *stored != "":
		return "panel"
	case stored == nil && fallback != "":
		return "environment"
	default:
		return "missing"
	}
}

func (s *Service) addressMapView(v commerce.AddressMapSettings) AddressMapSettingsView {
	runtime, err := s.resolveMapKeys(v)
	return AddressMapSettingsView{
		Version: v.Version, Enabled: v.Enabled, Ready: err == nil && runtime.Enabled(),
		DailyLimit: v.DailyLimit, CredentialsWritable: s.gatewayCipher != nil,
		WebKeySource:     mapKeySource(v.WebKey, s.addressMapEnv.WebKey),
		ServiceKeySource: mapKeySource(v.ServiceKey, s.addressMapEnv.ServiceKey),
	}
}

func (s *Service) ReadAddressMapSettings(ctx context.Context, a identity.User) (AddressMapSettingsEditorView, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return AddressMapSettingsEditorView{}, err
	}
	if err := integrationAdmin(w, a); err != nil {
		return AddressMapSettingsEditorView{}, err
	}
	v := s.currentAddressMap(w)
	keys, readErr := s.resolveMapKeys(v)
	return AddressMapSettingsEditorView{AddressMapSettingsView: s.addressMapView(v), WebKey: keys.WebKey, ServiceKey: keys.ServiceKey, CredentialReadError: readErr != nil}, nil
}

func (s *Service) updateMapKey(previous *string, label, value string, clear bool) (*string, error) {
	value = strings.TrimSpace(value)
	if clear {
		if value != "" {
			return nil, ErrInvalid
		}
		empty := ""
		return &empty, nil
	}
	if value == "" {
		return previous, nil
	}
	if len(value) > 512 || strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return nil, ErrInvalid
	}
	encrypted, err := s.sealIntegrationSecret(label, value)
	if err != nil {
		return nil, err
	}
	return &encrypted, nil
}

func (s *Service) SaveAddressMapSettings(ctx context.Context, a identity.User, in AddressMapSettingsInput, key string) (json.RawMessage, error) {
	return s.mutateCommerce(ctx, "address-map-settings:"+a.ID, key, in, func(w Workspace) error {
		return integrationAdmin(w, a)
	}, func(w *Workspace, id string, now time.Time) (any, error) {
		v := s.currentAddressMap(*w)
		if in.Version != v.Version {
			return nil, ErrConflict
		}
		if in.DailyLimit < 1 || in.DailyLimit > mapMaxLimit {
			return nil, ErrInvalid
		}
		web, err := s.updateMapKey(v.WebKey, mapWebSecret, in.WebKey, in.ClearWebKey)
		if err != nil {
			return nil, err
		}
		api, err := s.updateMapKey(v.ServiceKey, mapAPISecret, in.ServiceKey, in.ClearServiceKey)
		if err != nil {
			return nil, err
		}
		v.WebKey, v.ServiceKey = web, api
		v.Enabled, v.DailyLimit = in.Enabled, in.DailyLimit
		v.Version++
		view := s.addressMapView(v)
		if in.Enabled && !view.Ready {
			return nil, ErrInvalid
		}
		commerceState(w).AddressMapSettings = &v
		w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "integrations.neshan.settings", At: now})
		return view, nil
	})
}
