package backoffice

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type torobPayAdapter struct{}

type torobPayError struct {
	Code      int `json:"code"`
	ErrorCode int `json:"errorCode"`
}

type torobPayReply struct {
	AccessToken string        `json:"access_token"`
	Successful  bool          `json:"successful"`
	Error       torobPayError `json:"error"`
	ErrorData   torobPayError `json:"errorData"`
	Response    struct {
		Eligible       bool   `json:"eligible"`
		PaymentToken   string `json:"paymentToken"`
		PaymentPageURL string `json:"paymentPageUrl"`
		Status         string `json:"status"`
		Amount         int64  `json:"amount"`
		TransactionID  string `json:"transactionId"`
	} `json:"response"`
}

var torobPayMessages = map[int]string{
	1000: "احراز هویت ترب‌پی یا اطلاعات درخواست معتبر نیست",
	1003: "ترب‌پی اطلاعات سفارش، نشانی یا شماره تماس را نپذیرفت",
	1005: "شناسهٔ پرداخت در ترب‌پی معتبر نیست",
	1007: "سفارش در ترب‌پی پیدا نشد",
	1011: "ترب‌پی مبلغ یا اطلاعات سفارش را نپذیرفت",
	1012: "مبلغ سفارش برای این عملیات قابل افزایش نیست",
	1013: "مبلغ سفارش باید بیشتر از صفر باشد",
	1014: "مبلغ قابل پرداخت نباید از مبلغ قبلی بیشتر شود",
	1016: "این سفارش دارای تخفیف در ترب‌پی قابل اصلاح نیست",
	1017: "ترب‌پی پذیرنده را پیدا نکرد",
	1023: "نام کاربری یا رمز API ترب‌پی معتبر نیست",
	1024: "نام کاربری یا رمز API ترب‌پی معتبر نیست",
	1048: "پرداخت به پذیرندهٔ این سفارش تعلق ندارد",
	1053: "ترب‌پی اجازهٔ تغییر وضعیت فعلی سفارش را نداد",
	1054: "مهلت این عملیات در ترب‌پی پایان یافته است",
	1065: "مهلت برگشت اولیهٔ ترب‌پی پایان یافته است",
	1099: "پذیرندهٔ ترب‌پی غیرفعال است",
	1100: "قرارداد ترب‌پی فعال نیست",
}

func torobPayJSON(ctx context.Context, client *http.Client, c gatewayConnection, stage, method, path, token string,
	query url.Values, input, safe map[string]any) (torobPayReply, commerce.GatewayCall, error) {
	var reply torobPayReply
	endpoint := c.BaseURL + path
	safeEndpoint := endpoint
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
		if query.Has("amount") {
			safeEndpoint += "?amount=" + url.QueryEscape(query.Get("amount"))
		} else {
			safeEndpoint += "?paymentToken=<PAYMENT_TOKEN>"
		}
	}
	call := gatewayCall(stage, method, safeEndpoint, safe)
	raw, err := json.Marshal(input)
	if err != nil {
		return reply, call, errGatewayResponse
	}
	var body io.Reader
	if input != nil {
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return reply, call, errGatewayResponse
	}
	req.Header.Set("Accept", "application/json")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if stage == "authentication" {
		req.SetBasicAuth(c.TorobCredentials["client_id"], c.TorobCredentials["client_secret"])
		call.Curl += " --header 'Authorization: Basic <CREDENTIALS>'"
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
		call.Curl += " --header 'Authorization: Bearer <ACCESS_TOKEN>'"
	}
	res, err := client.Do(req)
	if err != nil {
		call.CustomerMessage = "ارتباط با ترب‌پی برقرار نشد. وضعیت همین سفارش را دوباره بررسی کنید."
		return reply, call, errGatewayTransport
	}
	defer res.Body.Close()
	call.HTTPStatus = res.StatusCode
	raw, err = io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, &reply) != nil {
		call.CustomerMessage = "ترب‌پی پاسخ معتبری برنگرداند."
		if res.StatusCode >= 400 {
			call.CustomerMessage += " (HTTP " + strconv.Itoa(res.StatusCode) + ")"
		}
		return reply, call, errGatewayResponse
	}
	code := reply.Error.Code
	if code == 0 {
		code = reply.ErrorData.ErrorCode
	}
	status := reply.Response.Status
	if status != "PENDING" && status != "VERIFY" && status != "SETTLE" && status != "REVERT" {
		status = ""
	}
	ref := reply.Response.TransactionID
	if !digipayIdentifier.MatchString(ref) || stage == "request" {
		ref = ""
	}
	meta := map[string]any{"successful": reply.Successful || stage == "authentication" && reply.AccessToken != ""}
	if stage == "eligibility" {
		meta["eligible"] = reply.Response.Eligible
	}
	if status != "" {
		meta["status"] = status
	}
	if reply.Response.Amount > 0 {
		meta["amount"] = reply.Response.Amount
	}
	if ref != "" {
		meta["transactionId"] = ref
	}
	if code > 0 {
		meta["code"] = code
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || (stage != "authentication" && !reply.Successful) ||
		stage == "authentication" && (reply.AccessToken == "" || len(reply.AccessToken) > 8192) {
		msg := torobPayMessages[code]
		if msg == "" {
			msg = "ترب‌پی درخواست را تأیید نکرد"
		}
		if code > 0 {
			msg += " (کد " + strconv.Itoa(code) + ")"
		} else if res.StatusCode >= 400 {
			msg += " (HTTP " + strconv.Itoa(res.StatusCode) + ")"
		}
		call.CustomerMessage = msg + "."
	}
	recordGatewayReply(&call, meta, call.CustomerMessage, "")
	if call.CustomerMessage != "" {
		return reply, call, errGatewayResponse
	}
	return reply, call, nil
}

var torobPayJWT struct {
	sync.Mutex
	key, token string
	until      time.Time
}

func torobPayAccess(ctx context.Context, client *http.Client, c gatewayConnection) (string, commerce.GatewayCall, error) {
	fields, _ := json.Marshal(c.TorobCredentials)
	key := hashToken(string(fields))
	if client == gatewayClient {
		torobPayJWT.Lock()
		if torobPayJWT.key == key && time.Now().Before(torobPayJWT.until) {
			token := torobPayJWT.token
			torobPayJWT.Unlock()
			return token, commerce.GatewayCall{}, nil
		}
		torobPayJWT.Unlock()
	}
	reply, call, err := torobPayJSON(ctx, client, c, "authentication", http.MethodPost, "/api/online/v1/oauth/token", "", nil,
		map[string]any{"username": c.TorobCredentials["username"], "password": c.TorobCredentials["api_password"]},
		map[string]any{"username": "<USERNAME>", "password": "<PASSWORD>"})
	if err == nil && client == gatewayClient {
		torobPayJWT.Lock()
		torobPayJWT.key, torobPayJWT.token, torobPayJWT.until = key, reply.AccessToken, time.Now().Add(45*time.Minute)
		torobPayJWT.Unlock()
	}
	return reply.AccessToken, call, err
}

func linkTorobPayCalls(calls ...commerce.GatewayCall) commerce.GatewayCall {
	var head commerce.GatewayCall
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Stage == "" {
			continue
		}
		if head.Stage != "" {
			next := head
			calls[i].Followup = &next
			if calls[i].CustomerMessage == "" {
				calls[i].CustomerMessage = head.CustomerMessage
			}
		}
		head = calls[i]
	}
	return head
}

func torobPayEligibility(ctx context.Context, client *http.Client, c gatewayConnection, token string, amount int64) (bool, commerce.GatewayCall, error) {
	reply, call, err := torobPayJSON(ctx, client, c, "eligibility", http.MethodGet, "/api/online/offer/v1/eligible", token,
		url.Values{"amount": {strconv.FormatInt(amount, 10)}}, nil, nil)
	if err == nil && !reply.Response.Eligible {
		call.CustomerMessage = "ترب‌پی این مبلغ را برای پرداخت اعتباری نپذیرفت."
	}
	return reply.Response.Eligible, call, err
}

func (s *Service) torobPayAvailableForAmount(ctx context.Context, w Workspace, amount commerce.Amount) bool {
	g, ok := configuredGateway(w, torobPayProvider)
	if !ok {
		return false
	}
	c, err := s.paymentConnection(g)
	if err != nil {
		return false
	}
	if c.Environment == torobPaySimulation {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	token, _, err := torobPayAccess(ctx, s.checkoutHTTP(), c)
	if err != nil {
		return false
	}
	yes, _, err := torobPayEligibility(ctx, s.checkoutHTTP(), c, token, int64(amount))
	return err == nil && yes
}

func torobPayRedirectURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.Port() != "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "torobpay.com" && !strings.HasSuffix(host, ".torobpay.com") {
		return ""
	}
	return u.String()
}

func (torobPayAdapter) redirect(gatewayConnection, string) string { return "" }

func (torobPayAdapter) request(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	if c.Environment == torobPaySimulation {
		call := gatewayCall("request", http.MethodPost, "local-simulation:torobpay/token", map[string]any{"amount": a.ProviderAmount})
		call.Response = `{"simulation":true,"successful":true}`
		return hashToken("torobpay-simulation:" + a.RequestToken), call, nil
	}
	if a.TorobOrder == nil {
		call := gatewayCall("request", http.MethodPost, c.BaseURL+"/api/online/payment/v1/token", nil)
		call.CustomerMessage = "برای پرداخت ترب‌پی اطلاعات حساب مشتری، سبد و نشانی سفارش را بررسی کنید."
		return "", call, errGatewayResponse
	}
	token, auth, err := torobPayAccess(ctx, client, c)
	if err != nil {
		return "", auth, err
	}
	eligible, eligibility, err := torobPayEligibility(ctx, client, c, token, a.ProviderAmount)
	if err != nil || !eligible {
		return "", linkTorobPayCalls(auth, eligibility), errGatewayResponse
	}
	safe := map[string]any{"amount": a.ProviderAmount, "transactionId": a.RequestToken, "paymentMethodTypeDto": c.TorobPaymentType,
		"returnURL": "<CALLBACK>", "cartList": "<ORDER_LINES>", "registration_phone_number": "<CUSTOMER_PHONE>", "address": "<SHIPPING_ADDRESS>"}
	a.TorobOrder["paymentMethodTypeDto"] = c.TorobPaymentType
	res, call, err := torobPayJSON(ctx, client, c, "request", http.MethodPost, "/api/online/payment/v1/token", token, nil, a.TorobOrder, safe)
	if err != nil {
		return "", linkTorobPayCalls(auth, eligibility, call), err
	}
	if res.Response.PaymentToken == "" || len(res.Response.PaymentToken) > 512 || torobPayRedirectURL(res.Response.PaymentPageURL) == "" {
		call.CustomerMessage = "ترب‌پی شناسه یا نشانی معتبر پرداخت برنگرداند."
		return "", linkTorobPayCalls(auth, eligibility, call), errGatewayResponse
	}
	a.ProviderRedirect = res.Response.PaymentPageURL
	return res.Response.PaymentToken, linkTorobPayCalls(auth, eligibility, call), nil
}

func torobPayReadStatus(ctx context.Context, client *http.Client, c gatewayConnection, token string, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	res, call, err := torobPayJSON(ctx, client, c, "status", http.MethodGet, "/api/online/payment/v1/status", token,
		url.Values{"paymentToken": {a.ResponseToken}}, nil, nil)
	if err == nil && (res.Response.Amount != a.ProviderAmount || res.Response.TransactionID != a.RequestToken) {
		call.CustomerMessage = "مبلغ یا شناسهٔ پرداخت ترب‌پی با سفارش مطابقت ندارد."
		err = errGatewayResponse
	}
	return res.Response.Status, call, err
}

func (torobPayAdapter) verify(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	if c.Environment == torobPaySimulation {
		call := gatewayCall("verify", http.MethodPost, "local-simulation:torobpay/verify", map[string]any{"amount": a.ProviderAmount})
		if a.SimulationResult == "success" {
			call.Response = `{"simulation":true,"status":"SETTLE"}`
			return "TEST-" + a.RequestToken, call, nil
		}
		return "", call, errGatewayPending
	}
	token, auth, err := torobPayAccess(ctx, client, c)
	if err != nil {
		return "", auth, err
	}
	status, inquiry, err := torobPayReadStatus(ctx, client, c, token, a)
	if err != nil {
		return "", linkTorobPayCalls(auth, inquiry), err
	}
	switch status {
	case "SETTLE":
		return a.RequestToken, linkTorobPayCalls(auth, inquiry), nil
	case "REVERT":
		inquiry.CustomerMessage = "ترب‌پی پرداخت را ناموفق یا لغوشده اعلام کرد (REVERT)."
		return "", linkTorobPayCalls(auth, inquiry), errGatewayDeclined
	case "VERIFY", "PENDING":
	default:
		inquiry.CustomerMessage = "ترب‌پی وضعیت قابل تشخیصی برنگرداند."
		return "", linkTorobPayCalls(auth, inquiry), errGatewayResponse
	}
	if !a.TorobCanSettle {
		inquiry.CustomerMessage = "رزرو سفارش قابل نهایی‌شدن نیست. وضعیت پرداخت ترب‌پی را از پشتیبانی پیگیری کنید."
		return "", linkTorobPayCalls(auth, inquiry), errGatewayPending
	}
	input := map[string]any{"paymentToken": a.ResponseToken}
	safe := map[string]any{"paymentToken": "<PAYMENT_TOKEN>"}
	var verify commerce.GatewayCall
	if status == "PENDING" {
		result, call, verifyErr := torobPayJSON(ctx, client, c, "verify", http.MethodPost, "/api/online/payment/v1/verify", token, nil, input, safe)
		verify = call
		if verifyErr != nil || result.Response.TransactionID != a.RequestToken {
			if verifyErr == nil {
				verify.CustomerMessage = "شناسهٔ پاسخ تأیید ترب‌پی با سفارش مطابقت ندارد."
				return "", linkTorobPayCalls(auth, inquiry, verify), errGatewayResponse
			}
			return "", linkTorobPayCalls(auth, inquiry, verify), errGatewayPending
		}
	}
	result, settle, err := torobPayJSON(ctx, client, c, "settle", http.MethodPost, "/api/online/payment/v1/settle", token, nil, input, safe)
	if err == nil && result.Response.TransactionID == a.RequestToken {
		return a.RequestToken, linkTorobPayCalls(auth, inquiry, verify, settle), nil
	}
	status, check, statusErr := torobPayReadStatus(ctx, client, c, token, a)
	if statusErr == nil && status == "SETTLE" {
		settle.CustomerMessage = ""
		return a.RequestToken, linkTorobPayCalls(auth, inquiry, verify, settle, check), nil
	}
	if statusErr == nil && status == "REVERT" {
		check.CustomerMessage = "ترب‌پی پرداخت را ناموفق یا لغوشده اعلام کرد (REVERT)."
		return "", linkTorobPayCalls(auth, inquiry, verify, settle, check), errGatewayDeclined
	}
	check.CustomerMessage = "نهایی‌شدن پرداخت ترب‌پی هنوز تأیید نشده است. همین سفارش را پیگیری کنید."
	return "", linkTorobPayCalls(auth, inquiry, verify, settle, check), errGatewayPending
}
