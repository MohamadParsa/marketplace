package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type staffLookupWindow struct {
	started time.Time
	count   int
}

// ResolveStaffSurface is a routing hint, never an authentication or a role grant.
// Unknown/inactive/customer-only numbers keep the requested surface, so the
// response does not distinguish these cases or disclose user/store information.
func (s *Service) ResolveStaffSurface(ctx context.Context, preferred identity.Surface, phone, peer string) (identity.Surface, error) {
	phone = identity.NormalizePhone(phone)
	if (preferred != identity.SurfaceBackoffice && preferred != identity.SurfaceSeller) || len(phone) != 11 || !strings.HasPrefix(phone, "09") || strings.IndexFunc(phone, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return "", identity.ErrInvalidCredentials
	}
	if !s.allowStaffLookup(phone, peer) {
		return "", identity.ErrRateLimit
	}
	alternate := identity.SurfaceSeller
	if preferred == alternate {
		alternate = identity.SurfaceBackoffice
	}
	for _, surface := range []identity.Surface{preferred, alternate} {
		user, err := s.users.FindByPhone(ctx, surface, phone)
		if err == nil && user.Active {
			return surface, nil
		}
		if err != nil && !errors.Is(err, identity.ErrUnknown) && !errors.Is(err, identity.ErrInactive) {
			return "", err
		}
	}
	return preferred, nil
}

func (s *Service) allowStaffLookup(phone, peer string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	if s.staffLookups == nil {
		s.staffLookups = make(map[string]staffLookupWindow)
	}
	for key, window := range s.staffLookups {
		if now.Sub(window.started) >= time.Minute {
			delete(s.staffLookups, key)
		}
	}
	// Peer comes from the transport connection, never an untrusted forwarding header.
	// Both entry points share these buckets; changing surface cannot reset a limit.
	phoneHash, peerHash := sha256.Sum256([]byte(phone)), sha256.Sum256([]byte(peer))
	buckets := []struct {
		key   string
		limit int
	}{{"peer:" + hex.EncodeToString(peerHash[:]), 120}, {"phone:" + hex.EncodeToString(phoneHash[:]), 10}}
	newKeys := 0
	for _, bucket := range buckets {
		window, exists := s.staffLookups[bucket.key]
		if !exists {
			newKeys++
		}
		if window.count >= bucket.limit {
			return false
		}
	}
	// Exhausting space for new keys must not block already tracked login pairs.
	if len(s.staffLookups)+newKeys > 10000 {
		return false
	}
	for _, bucket := range buckets {
		window := s.staffLookups[bucket.key]
		if window.count == 0 {
			window.started = now
		}
		window.count++
		s.staffLookups[bucket.key] = window
	}
	return true
}
