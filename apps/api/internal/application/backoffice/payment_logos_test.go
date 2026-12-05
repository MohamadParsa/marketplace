package backoffice

import (
	"bytes"
	"context"
	"image/png"
	"strings"
	"testing"
)

func TestDigipayDefaultLogoAndUploadOverride(t *testing.T) {
	service := &Service{}
	if got := paymentLogoURL(digipayProvider, ""); got != "/payment-logos/digipay" {
		t.Fatalf("default logo URL = %q", got)
	}
	id := "payment-logo-" + strings.Repeat("a", 64)
	if got := paymentLogoURL(digipayProvider, id); got != "/payment-logos/"+id {
		t.Fatalf("uploaded logo URL = %q", got)
	}

	data, err := service.ReadPaymentLogo(context.Background(), digipayProvider)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("invalid built-in PNG: %v", err)
	}
	if img.Width <= 0 || img.Height <= 0 || img.Width > MaxPaymentLogoDimension || img.Height > MaxPaymentLogoDimension || len(data) > MaxPaymentLogoBytes {
		t.Fatalf("unexpected built-in logo dimensions or size: %dx%d, %d bytes", img.Width, img.Height, len(data))
	}
}
