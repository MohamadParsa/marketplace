package backoffice

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

var ErrGatewayCallbackUnavailable = errors.New("gateway_callback_not_configured")

// Callback routes belong to the storefront and are derived from its configured origin.
const ZarinpalCallbackPath = "/payments/zarinpal/callback"
const ZibalCallbackPath = "/payments/zibal/callback"
const DigipayCallbackPath = "/payments/digipay/callback"
const TorobPayCallbackPath = "/payments/torobpay/callback"
const CarbonCallbackPath = "/payments/carbon/callback"

func (s *Service) ConfigureGatewayCallbackBase(base string, allowLocalHTTP bool) error {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base != "" {
		if _, err := buildGatewayCallbackURL("zarinpal", base, allowLocalHTTP); err != nil {
			return err
		}
	}
	s.gatewayPublicBaseURL, s.gatewayLocalCallback = base, allowLocalHTTP
	return nil
}

func (s *Service) GatewayCallbackURL(provider string) (string, error) {
	return buildGatewayCallbackURL(provider, s.gatewayPublicBaseURL, s.gatewayLocalCallback)
}

// Only a loopback alias of the configured development origin may come from the request.
func (s *Service) localGatewayReturnOrigin(host string) string {
	if !s.gatewayLocalCallback {
		return ""
	}
	base, err := url.Parse(s.gatewayPublicBaseURL)
	if err != nil || base.Scheme != "http" || !gatewayLoopbackHost(base.Hostname()) {
		return ""
	}
	candidate, err := url.Parse("http://" + host)
	if err != nil || candidate.User != nil || candidate.Path != "" || candidate.RawQuery != "" || candidate.ForceQuery ||
		candidate.Fragment != "" || candidate.Port() != base.Port() || !gatewayLoopbackHost(candidate.Hostname()) {
		return ""
	}
	return candidate.String()
}

func gatewayLoopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func (s *Service) GatewaySessionCookieSecure(host string) bool {
	return s.localGatewayReturnOrigin(host) == ""
}

func (s *Service) gatewayCallbackForRequest(provider, host string) (string, error) {
	if local := s.localGatewayReturnOrigin(host); local != "" {
		return buildGatewayCallbackURL(provider, local, true)
	}
	return s.GatewayCallbackURL(provider)
}

func buildGatewayCallbackURL(provider, base string, allowLocalHTTP bool) (string, error) {
	var path string
	switch provider {
	case "zarinpal":
		path = ZarinpalCallbackPath
	case "zibal":
		path = ZibalCallbackPath
	case digipayProvider:
		path = DigipayCallbackPath
	case torobPayProvider:
		path = TorobPayCallbackPath
	case carbonProvider:
		path = CarbonCallbackPath
	default:
		return "", ErrInvalid
	}
	if base == "" {
		return "", ErrGatewayCallbackUnavailable
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") || len(base) > 2048 {
		return "", ErrGatewayCallbackUnavailable
	}
	loopback := u.Hostname() == "localhost"
	if ip := net.ParseIP(u.Hostname()); ip != nil {
		loopback = ip.IsLoopback()
	}
	if u.Scheme != "https" && !(allowLocalHTTP && loopback && u.Scheme == "http") {
		return "", ErrGatewayCallbackUnavailable
	}
	u.Path = path
	return u.String(), nil
}
