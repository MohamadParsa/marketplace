package backoffice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

var digipayRequiredCredentials = []string{"client_id", "client_secret", "username", "api_password"}
var digipayMobile = regexp.MustCompile("^09[0-9]{9}$")
var digipayIdentifier = regexp.MustCompile("^[A-Za-z0-9._:-]{1,160}$")

const digipayProtocolVersion = "2026-12-05"

type digipayAdapter struct{}

func digipayCredentialsReady(fields map[string]string) bool {
	for _, name := range digipayRequiredCredentials {
		if strings.TrimSpace(fields[name]) == "" {
			return false
		}
	}
	return !strings.Contains(fields["client_id"], ":")
}

type DigipayConnectionCheck struct {
	Connected  bool   `json:"connected"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"http_status,omitempty"`
}

// TestDigipayConnection only authenticates, without creating any payment or order.
// It is independent of the selected payment mode so that setup can be checked before activation.
func (s *Service) TestDigipayConnection(ctx context.Context, actor identity.User) (DigipayConnectionCheck, error) {
	w, err := s.repository.Snapshot(ctx)
	if err != nil {
		return DigipayConnectionCheck{}, err
	}
	if err = integrationAdmin(w, actor); err != nil {
		return DigipayConnectionCheck{}, err
	}
	if !s.gatewayLocalCallback {
		return DigipayConnectionCheck{}, ErrForbidden
	}
	settings, ok := configuredGateway(w, digipayProvider)
	if !ok {
		return DigipayConnectionCheck{Message: "ابتدا اطلاعات اتصال دیجی‌پی را وارد و ذخیره کنید."}, nil
	}
	credentials, err := s.readGatewayCredentials(settings)
	if err != nil {
		return DigipayConnectionCheck{}, err
	}
	if !digipayCredentialsReady(credentials) {
		return DigipayConnectionCheck{Message: "برای تست اتصال، شناسه و کلید کلاینت و نام کاربری و رمز API را وارد و ذخیره کنید."}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, call, err := digipayAccessToken(ctx, s.checkoutHTTP(), gatewayConnection{BaseURL: digipayOfficialBase, DigipayCredentials: credentials})
	if err != nil {
		return DigipayConnectionCheck{Message: call.CustomerMessage, HTTPStatus: call.HTTPStatus}, nil
	}
	return DigipayConnectionCheck{Connected: true, Message: "احراز هویت دیجی‌پی موفق بود. پرداختی ایجاد نشد.", HTTPStatus: call.HTTPStatus}, nil
}

func digipayRedirectURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.Port() != "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "mydigipay.com" && host != "www.mydigipay.com" && host != "pay.mydigipay.com" {
		return ""
	}
	return u.String()
}

type digipayReply struct {
	Result *struct {
		Status  *int   `json:"status"`
		Title   string `json:"title"`
		Message string `json:"message"`
		Level   string `json:"level"`
	} `json:"result"`
	Ticket       string `json:"ticket"`
	RedirectURL  string `json:"redirectUrl"`
	ProviderID   string `json:"providerId"`
	TrackingCode string `json:"trackingCode"`
	Amount       int64  `json:"amount"`
	Gateway      int    `json:"paymentGateway"`
	RRN          string `json:"rrn"`
}

func digipayDo(client *http.Client, req *http.Request, call *commerce.GatewayCall, out any) error {
	res, err := client.Do(req)
	if err != nil {
		return errGatewayTransport
	}
	defer res.Body.Close()
	call.HTTPStatus = res.StatusCode
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, out) != nil {
		call.Message = "پاسخ دیجی‌پی خوانا یا در قالب مورد انتظار نبود."
		call.CustomerMessage = digipayCustomerError(0, call.HTTPStatus)
		return errGatewayResponse
	}
	return nil
}

func digipaySanitized(text string, c gatewayConnection, more ...string) string {
	for _, field := range digipayRequiredCredentials {
		if v := c.DigipayCredentials[field]; v != "" {
			text = strings.ReplaceAll(text, v, "<REDACTED>")
		}
	}
	for _, v := range more {
		if v != "" {
			text = strings.ReplaceAll(text, v, "<REDACTED>")
		}
	}
	return safeProviderMessage(text, "")
}

func digipayAccessToken(ctx context.Context, client *http.Client, c gatewayConnection) (string, commerce.GatewayCall, error) {
	endpoint := c.BaseURL + "/oauth/token"
	call := gatewayCall("oauth", http.MethodPost, endpoint, nil)
	call.Curl += " --user '<CLIENT_ID>:<CLIENT_SECRET>' --form 'grant_type=password' --form 'username=<API_USERNAME>' --form 'password=<API_PASSWORD>'"
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("grant_type", "password")
	_ = writer.WriteField("username", c.DigipayCredentials["username"])
	_ = writer.WriteField("password", c.DigipayCredentials["api_password"])
	_ = writer.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", call, errGatewayTransport
	}
	req.SetBasicAuth(c.DigipayCredentials["client_id"], c.DigipayCredentials["client_secret"])
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	var reply struct {
		digipayReply
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Type         string `json:"token_type"`
		Expires      int    `json:"expires_in"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
	}
	if err = digipayDo(client, req, &call, &reply); err != nil {
		if call.CustomerMessage == "" {
			call.CustomerMessage = "ارتباط با سرویس احراز هویت دیجی‌پی برقرار نشد."
		}
		return "", call, err
	}
	status := 0
	message := strings.TrimSpace(reply.Error + " " + reply.Description)
	if reply.Result != nil {
		if reply.Result.Status != nil {
			status = *reply.Result.Status
		}
		if reply.Result.Message != "" {
			message = reply.Result.Message
		}
	}
	recordGatewayReply(&call, map[string]any{"result": status, "token_type": digipaySanitized(reply.Type, c, reply.AccessToken, reply.RefreshToken), "expires_in": reply.Expires},
		digipaySanitized(message, c, reply.AccessToken, reply.RefreshToken), "")
	if call.HTTPStatus != http.StatusOK || status != 0 || reply.Error != "" || reply.AccessToken == "" || len(reply.AccessToken) > 8192 || strings.ContainsAny(reply.AccessToken, " \r\n\t") {
		call.CustomerMessage = digipayCustomerError(status, call.HTTPStatus)
		if status == 0 && call.HTTPStatus == http.StatusOK {
			call.CustomerMessage = "دیجی‌پی توکن معتبر اتصال را برنگرداند."
		}
		return "", call, errGatewayResponse
	}
	return reply.AccessToken, call, nil
}

func digipayJSON(ctx context.Context, client *http.Client, c gatewayConnection, token, stage, path string, input map[string]any, out *digipayReply) (commerce.GatewayCall, error) {
	endpoint := c.BaseURL + path
	call := gatewayCall(stage, http.MethodPost, endpoint, input)
	call.Curl += " --header 'Authorization: Bearer <ACCESS_TOKEN>' --header 'Agent: WEB' --header 'Digipay-Version: " + digipayProtocolVersion + "'"
	body, err := json.Marshal(input)
	if err != nil {
		return call, errGatewayResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return call, errGatewayTransport
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Agent", "WEB")
	req.Header.Set("Digipay-Version", digipayProtocolVersion)
	if err = digipayDo(client, req, &call, out); err != nil {
		return call, err
	}
	meta := map[string]any{}
	message := ""
	code := 0
	if out.Result != nil {
		if out.Result.Status != nil {
			code = *out.Result.Status
			meta["result"] = code
		}
		meta["title"] = digipaySanitized(out.Result.Title, c, token, out.Ticket)
		meta["level"] = digipaySanitized(out.Result.Level, c, token, out.Ticket)
		message = digipaySanitized(out.Result.Message, c, token, out.Ticket)
	}
	if stage == "request" {
		meta["ticket_received"] = out.Ticket != ""
		meta["redirect_received"] = out.RedirectURL != ""
	} else {
		meta["providerId"] = digipaySanitized(out.ProviderID, c, token)
		meta["trackingCode"] = digipaySanitized(out.TrackingCode, c, token)
		meta["amount"] = out.Amount
		meta["paymentGateway"] = out.Gateway
		meta["rrn"] = digipaySanitized(out.RRN, c, token)
	}
	recordGatewayReply(&call, meta, message, "")
	if call.HTTPStatus != http.StatusOK || out.Result == nil || out.Result.Status == nil || code != 0 {
		call.CustomerMessage = digipayCustomerError(code, call.HTTPStatus)
		if code == 9004 || code == 9011 {
			return call, errGatewayPending
		}
		if code == 9003 || code == 9005 || code == 9007 || code == 9009 || code == 9010 {
			return call, errGatewayDeclined
		}
		return call, errGatewayResponse
	}
	return call, nil
}

func (digipayAdapter) request(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	if c.Environment == digipaySimulation {
		return (digipaySimulationAdapter{}).request(ctx, client, c, a)
	}
	if c.Environment != gatewayLocalLive || a.Plan != "loan" || len(a.RequestToken) < 30 || !digipayMobile.MatchString(a.DigipayPhone) || len(a.DigipayItems) == 0 {
		call := gatewayCall("request", http.MethodPost, c.BaseURL+"/tickets/business?type=11", nil)
		call.Message = "شماره همراه حساب خریدار یا اطلاعات اقلام سبد برای دیجی‌پی معتبر نیست."
		call.CustomerMessage = call.Message
		return "", call, errGatewayResponse
	}
	token, auth, err := digipayAccessToken(ctx, client, c)
	if err != nil {
		return "", auth, err
	}
	body := map[string]any{"providerId": a.RequestToken, "cellNumber": a.DigipayPhone, "amount": a.ProviderAmount, "callbackUrl": a.CallbackURL,
		"basketDetailsDto": map[string]any{"basketId": a.RequestToken[:30], "items": a.DigipayItems}}
	var reply digipayReply
	call, err := digipayJSON(ctx, client, c, token, "request", "/tickets/business?type=11", body, &reply)
	if err == nil {
		a.ProviderRedirect = digipayRedirectURL(reply.RedirectURL)
		if a.ProviderRedirect == "" || !digipayIdentifier.MatchString(reply.Ticket) {
			err = errGatewayResponse
			call.CustomerMessage = "نشانی پرداخت معتبر از دیجی‌پی دریافت نشد."
		}
	}
	auth.Followup = &call
	if err != nil {
		return "", auth, err
	}
	return reply.Ticket, auth, nil
}

func (digipayAdapter) verify(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	if c.Environment == digipaySimulation {
		return (digipaySimulationAdapter{}).verify(ctx, client, c, a)
	}
	if c.Environment != gatewayLocalLive || a.Plan != "loan" || !digipayIdentifier.MatchString(a.TrackingCode) {
		return "", commerce.GatewayCall{}, errGatewayPending
	}
	token, auth, err := digipayAccessToken(ctx, client, c)
	if err != nil {
		return "", auth, err
	}
	var reply digipayReply
	call, err := digipayJSON(ctx, client, c, token, "verify", "/purchases/verify?type=5", map[string]any{"trackingCode": a.TrackingCode, "providerId": a.RequestToken}, &reply)
	if err == nil && (reply.Amount != a.ProviderAmount || reply.ProviderID != a.RequestToken || reply.TrackingCode != a.TrackingCode || reply.Gateway != 4) {
		err = errGatewayResponse
		call.CustomerMessage = "پاسخ تأیید دیجی‌پی با مبلغ، شناسه یا نوع پرداخت سفارش تطابق ندارد."
	}
	auth.Followup = &call
	if err != nil {
		return "", auth, err
	}
	return a.TrackingCode, auth, nil
}

func (digipayAdapter) redirect(gatewayConnection, string) string { return "" }

func digipayCustomerError(code, httpCode int) string {
	prefix := "دیجی‌پی"
	if msg := digipayErrors[code]; msg != "" {
		return fmt.Sprintf("%s: %s (کد %d)", prefix, msg, code)
	}
	switch httpCode {
	case 400:
		return prefix + ": اطلاعات درخواست را نپذیرفت."
	case 401, 403:
		return prefix + ": اتصال پذیرنده تأیید نشد. دسترسی API درگاه بررسی شود."
	case 404:
		return prefix + ": سرویس پرداخت پیدا نشد."
	case 429:
		return prefix + ": تعداد درخواست‌ها بیش از حد مجاز است. کمی بعد بررسی کنید."
	}
	if code != 0 {
		return prefix + ": پاسخ ناموفق (کد " + strconv.Itoa(code) + ")."
	}
	if httpCode != 0 {
		return prefix + ": پاسخ معتبر دریافت نشد (HTTP " + strconv.Itoa(httpCode) + ")."
	}
	return "ارتباط با دیجی‌پی برقرار نشد. وضعیت پرداخت را بررسی کنید."
}

var digipayErrors = map[int]string{
	1054: "اطلاعات درخواست معتبر نیست.", 1103: "سرویس یا طرح پرداخت در دسترس نیست.", 1121: "تراکنش پیدا نشد.",
	6024: "درخواست تکراری با اطلاعات متفاوت است.", 9000: "خرید در درگاه پیدا نشد.", 9001: "توکن پرداخت معتبر نیست.",
	9003: "مهلت پرداخت پایان یافته است.", 9004: "پرداخت هنوز در حال انجام است.", 9005: "این خرید قابل پرداخت نیست.",
	9006: "ارتباط با درگاه قطع شد.", 9007: "پرداخت موفق نبود.", 9008: "خرید با اطلاعات متفاوتی ثبت شده است.",
	9009: "مهلت تأیید پرداخت پایان یافته است.", 9010: "تأیید پرداخت ناموفق بود.", 9011: "نتیجهٔ تأیید هنوز مشخص نیست.",
	9012: "وضعیت فعلی خرید اجازهٔ این عملیات را نمی‌دهد.", 9022: "مبلغ استرداد از پرداخت بیشتر است.",
	9030: "شماره همراه خریدار لازم است.", 9031: "دیجی‌پی برای این حساب امکان صدور تیکت ندارد.",
	9035: "استرداد این خرید مجاز نیست.", 6312: "استرداد برای این نوع درخواست فعال نیست.", 6313: "استرداد موفق نبود.",
}
