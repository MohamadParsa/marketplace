package backoffice

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"regexp"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// The default Digipay wordmark is sourced from https://www.mydigipay.com/bck-assets/images/logos/logo.svg.
// The TorobPay icon is sourced from https://torobpay.com/apple-touch-icon-180x180.png.
//
//go:embed paymentlogos/*.png
var paymentLogos embed.FS

const MaxPaymentLogoBytes = 512 << 10
const MaxPaymentLogoDimension = 512

var paymentLogoID = regexp.MustCompile(`^payment-logo-[a-f0-9]{64}$`)

func isUploadedPaymentLogo(id string) bool { return paymentLogoID.MatchString(id) }

func paymentLogoURL(fallback, id string) string {
	if !isUploadedPaymentLogo(id) {
		switch fallback {
		case "zibal", "zarinpal", digipayProvider, torobPayProvider, "wallet", "card-transfer", "local":
			id = fallback
		default:
			id = "card-transfer"
		}
	}
	return "/payment-logos/" + id
}

func paymentLogoExists(w Workspace, id string) bool {
	if id == "" {
		return true
	}
	if !isUploadedPaymentLogo(id) {
		return false
	}
	for _, media := range w.IconMedia {
		if media.ID == id {
			return true
		}
	}
	return false
}

func (s *Service) UploadPaymentLogo(ctx context.Context, a identity.User, input []byte) (string, error) {
	if len(input) > MaxPaymentLogoBytes {
		return "", ErrIconTooLarge
	}
	data, err := normalizeRaster(input, MaxPaymentLogoBytes, MaxPaymentLogoDimension, MaxPaymentLogoDimension*MaxPaymentLogoDimension)
	if err != nil {
		return "", err
	}
	id := fmt.Sprintf("payment-logo-%x", sha256.Sum256(data))
	err = s.repository.Update(ctx, func(w *Workspace) error {
		if err := requireCommerceAdmin(*w, a, CommercePaymentWrite); err != nil {
			return err
		}
		if !paymentLogoExists(*w, id) {
			w.IconMedia = append(w.IconMedia, catalog.IconMedia{ID: id, Data: data})
		}
		return nil
	})
	return id, err
}

func (s *Service) ReadPaymentLogo(ctx context.Context, id string) ([]byte, error) {
	if !isUploadedPaymentLogo(id) {
		if strings.TrimPrefix(paymentLogoURL(id, ""), "/payment-logos/") != id {
			return nil, ErrNotFound
		}
		data, err := paymentLogos.ReadFile("paymentlogos/" + id + ".png")
		if err != nil {
			return nil, ErrNotFound
		}
		return data, nil
	}
	if r, ok := s.repository.(interface {
		ReadManagedCatalogMedia(context.Context, string) ([]byte, error)
	}); ok {
		return r.ReadManagedCatalogMedia(ctx, id)
	}
	w, err := s.repository.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	for _, media := range w.IconMedia {
		if media.ID == id {
			return s.catalogMediaBytes(ctx, media)
		}
	}
	return nil, ErrNotFound
}
