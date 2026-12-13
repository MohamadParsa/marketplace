package productemail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

// Sender uses an authenticated TLS-capable SMTP relay. An ambiguous result
// after sending DATA is not retried automatically.
type Sender struct {
	address, host, user, password string
	from                          mail.Address
	implicitTLS                   bool
}

func New(address, from, user, password string, implicitTLS bool) (*Sender, error) {
	host, port, err := net.SplitHostPort(address)
	sender, addrErr := mail.ParseAddress(from)
	if err != nil || host == "" || port == "" || addrErr != nil || strings.ContainsAny(from, "\r\n") || (user == "") != (password == "") {
		return nil, errors.New("invalid SMTP configuration")
	}
	return &Sender{address: address, host: host, user: user, password: password, from: *sender, implicitTLS: implicitTLS}, nil
}

func smtpOutcome(err error) string {
	var reply *textproto.Error
	if errors.As(err, &reply) && reply.Code >= 500 {
		return "failed"
	}
	return "retry"
}

func (s *Sender) SendProductEmail(parent context.Context, m backoffice.ProductAlertEmail) string {
	to, err := mail.ParseAddress(m.Email)
	if err != nil || to.Address != m.Email || strings.ContainsAny(m.Email+m.Subject, "\r\n") {
		return "failed"
	}
	text, err := s.message(*to, m)
	if err != nil {
		return "failed"
	}

	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.address)
	if err != nil {
		return "retry"
	}
	defer raw.Close()
	if err = raw.SetDeadline(deadline); err != nil {
		return "retry"
	}
	tlsConfig := &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
	var conn net.Conn = raw
	if s.implicitTLS {
		secured := tls.Client(raw, tlsConfig)
		if err = secured.HandshakeContext(ctx); err != nil {
			return "retry"
		}
		conn = secured
	}
	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return smtpOutcome(err)
	}
	defer client.Close()
	if !s.implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return "failed"
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			return smtpOutcome(err)
		}
	}
	if s.user != "" {
		if err = client.Auth(smtp.PlainAuth("", s.user, s.password, s.host)); err != nil {
			return smtpOutcome(err)
		}
	}
	if err = client.Mail(s.from.Address); err != nil {
		return smtpOutcome(err)
	}
	if err = client.Rcpt(to.Address); err != nil {
		return smtpOutcome(err)
	}
	data, err := client.Data()
	if err != nil {
		return smtpOutcome(err)
	}
	if _, err = data.Write(text); err != nil {
		return "unknown"
	}
	if err = data.Close(); err != nil {
		var reply *textproto.Error
		if errors.As(err, &reply) {
			return smtpOutcome(err)
		}
		return "unknown"
	}
	return "accepted"
}

func (s *Sender) message(to mail.Address, m backoffice.ProductAlertEmail) ([]byte, error) {
	domain := strings.SplitN(s.from.Address, "@", 2)[1]
	var out bytes.Buffer
	fmt.Fprintf(&out, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
		s.from.String(), to.String(), mime.QEncoding.Encode("UTF-8", m.Subject), time.Now().Format(time.RFC1123Z), m.ID, domain)
	encode := quotedprintable.NewWriter(&out)
	if _, err := encode.Write([]byte(m.Body)); err != nil {
		return nil, err
	}
	if err := encode.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
