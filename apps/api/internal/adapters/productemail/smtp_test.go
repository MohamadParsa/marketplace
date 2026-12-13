package productemail

import (
	"mime"
	"net/mail"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func TestProductEmailMIMEAndConfiguration(t *testing.T) {
	s, err := New("smtp.example.test:587", "چریوا <notices@example.test>", "relay", "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.message(mail.Address{Address: "shopper@example.test"}, backoffice.ProductAlertEmail{ID: "stable-notice-id", Subject: "اعلان چریوا", Body: "موجود شد\nhttps://shop.example.test/product/demo"})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mail.ReadMessage(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || parsed.Header.Get("Message-ID") != "<stable-notice-id@example.test>" || subject != "اعلان چریوا" {
		t.Fatalf("wrong MIME headers: %+v", parsed.Header)
	}
	if _, err = New("smtp.example.test:587", "notices@example.test\r\nBcc: other@example.test", "", "", false); err == nil {
		t.Fatal("invalid header accepted")
	}
}
