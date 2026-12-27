package backoffice

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// Published in the "کلید عمومی ترب" section of Torob's token guide.
const defaultTorobFeedPublicKey = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAt6Mu4T0pBORY11W+QeM35UsmLO3vsf+6yKpFDEImFk0=
-----END PUBLIC KEY-----`

func parseTorobFeedPublicKey(value string) (ed25519.PublicKey, string, error) {
	if value = strings.TrimSpace(value); len(value) > 1024 || !strings.HasPrefix(value, "-----BEGIN PUBLIC KEY-----") {
		return nil, "", ErrInvalid
	}
	block, rest := pem.Decode([]byte(value))
	if block == nil || block.Type != "PUBLIC KEY" || len(block.Headers) != 0 || strings.TrimSpace(string(rest)) != "" {
		return nil, "", ErrInvalid
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, "", ErrInvalid
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, "", ErrInvalid
	}
	return key, strings.TrimSpace(string(pem.EncodeToMemory(block))), nil
}

func torobFeedSettings(w Workspace) commerce.TorobFeedSettings {
	if w.Commerce != nil && w.Commerce.Integrations != nil && w.Commerce.Integrations.TorobFeed != nil {
		return *w.Commerce.Integrations.TorobFeed
	}
	return commerce.TorobFeedSettings{PublicKey: defaultTorobFeedPublicKey}
}

func (s *Service) ReadTorobFeedSettings(ctx context.Context, actor identity.User) (commerce.TorobFeedSettings, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return commerce.TorobFeedSettings{}, err
	}
	if err = integrationAdmin(w, actor); err != nil {
		return commerce.TorobFeedSettings{}, err
	}
	return torobFeedSettings(w), nil
}

func (s *Service) SaveTorobFeedSettings(ctx context.Context, actor identity.User, input commerce.TorobFeedSettings, idempotencyKey string) (json.RawMessage, error) {
	return s.mutateCommerceState(ctx, "torob-feed-settings:"+actor.ID, idempotencyKey, input,
		func(w Workspace) error { return integrationAdmin(w, actor) },
		func(w *Workspace, id string, now time.Time) (any, error) {
			current := torobFeedSettings(*w)
			if current.Version != input.Version {
				return nil, ErrConflict
			}
			_, publicKey, err := parseTorobFeedPublicKey(input.PublicKey)
			if err != nil {
				return nil, err
			}
			if publicKey == current.PublicKey {
				return current, nil
			}
			next := commerce.TorobFeedSettings{Version: current.Version + 1, PublicKey: publicKey}
			integrations(w).TorobFeed = &next
			w.Audit = append(w.Audit, Audit{ID: id, Actor: actor.ID, Action: "integrations.torob-feed.settings", At: now})
			return next, nil
		}, nil, false)
}

func (s *Service) TorobFeedVerificationKey(ctx context.Context) (ed25519.PublicKey, error) {
	var keyPEM string
	if repo, ok := s.repository.(interface {
		TorobFeedPublicKey(context.Context) (*string, error)
	}); ok {
		saved, err := repo.TorobFeedPublicKey(ctx)
		if err != nil {
			return nil, err
		}
		keyPEM = defaultTorobFeedPublicKey
		if saved != nil {
			keyPEM = *saved
		}
	} else {
		w, err := s.repository.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		keyPEM = torobFeedSettings(w).PublicKey
	}
	key, _, err := parseTorobFeedPublicKey(keyPEM)
	return key, err
}
