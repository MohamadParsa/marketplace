package backoffice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const zibalBaseURL = "https://gateway.zibal.ir"

var errGatewayResponse = errors.New("gateway_invalid_response")
var errGatewayTransport = errors.New("gateway_connection_failed")
var errGatewayDeclined = errors.New("gateway_payment_declined")
var errGatewayPending = errors.New("gateway_payment_pending")

type gatewayConnection struct {
	Provider, Environment, Merchant, BaseURL string
	Currency                                 commerce.Currency
	AutoVerify                               bool
	VerifyRetries                            int
	DigipayCredentials                       map[string]string
	TorobCredentials                         map[string]string
	TorobPaymentType                         string
	CarbonRedirectHost                       string
}

type gatewayAdapter interface {
	request(context.Context, *http.Client, gatewayConnection, *commerce.GatewayAttempt) (string, commerce.GatewayCall, error)
	verify(context.Context, *http.Client, gatewayConnection, *commerce.GatewayAttempt) (string, commerce.GatewayCall, error)
	redirect(gatewayConnection, string) string
}

type zibalAdapter struct{}
type zarinpalAdapter struct{}

var gatewayAdapters = map[string]gatewayAdapter{"zibal": zibalAdapter{}, "zarinpal": zarinpalAdapter{}, digipayProvider: digipayAdapter{}, torobPayProvider: torobPayAdapter{}, carbonProvider: carbonAdapter{}}

var gatewayClient = &http.Client{
	Timeout:       8 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func shellArgument(v string) string {
	return "'" + strings.ReplaceAll(v, "'", "'\"'\"'") + "'"
}

func gatewayCall(stage, method, endpoint string, payload map[string]any) commerce.GatewayCall {
	call := commerce.GatewayCall{Stage: stage, At: time.Now().UTC(), Curl: "curl --request " + method + " " + shellArgument(endpoint)}
	if payload != nil {
		safe := make(map[string]any, len(payload))
		for k, v := range payload {
			switch k {
			case "merchant_id", "merchant":
				safe[k] = "<MERCHANT>"
			case "cellNumber":
				safe[k] = "<CUSTOMER_PHONE>"
			default:
				safe[k] = v
			}
		}
		body, _ := json.Marshal(safe)
		call.Curl += " --header 'Content-Type: application/json' --data-raw " + shellArgument(string(body))
	}
	return call
}

func gatewayPost(ctx context.Context, client *http.Client, stage, endpoint string, input map[string]any, out any) (commerce.GatewayCall, error) {
	return gatewayPostWithTrace(ctx, client, endpoint, input, out, gatewayCall(stage, http.MethodPost, endpoint, input))
}

func gatewayPostWithTrace(ctx context.Context, client *http.Client, endpoint string, input map[string]any, out any, call commerce.GatewayCall) (commerce.GatewayCall, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return call, errGatewayResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return call, errGatewayTransport
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return call, errGatewayTransport
	}
	defer res.Body.Close()
	call.HTTPStatus = res.StatusCode
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, out) != nil {
		return call, errGatewayResponse
	}
	// Keep documented fields only. A raw provider body can contain PAN or identifiers unrelated to the order.
	return call, nil
}

func safeProviderMessage(text, merchant string) string {
	if merchant != "" && merchant != "zibal" {
		text = strings.ReplaceAll(text, merchant, "<MERCHANT>")
	}
	r := []rune(strings.TrimSpace(text))
	if len(r) > 360 {
		r = r[:360]
	}
	return string(r)
}

func recordGatewayReply(call *commerce.GatewayCall, fields map[string]any, message, merchant string) {
	call.Message = safeProviderMessage(message, merchant)
	fields["message"] = call.Message
	raw, _ := json.Marshal(fields)
	call.Response = string(raw)
}

type zibalReply struct {
	TrackID   int64       `json:"trackId"`
	Result    int         `json:"result"`
	Status    int         `json:"status"`
	Amount    int64       `json:"amount"`
	Reference json.Number `json:"refNumber"`
	OrderID   string      `json:"orderId"`
	Message   string      `json:"message"`
}

func (zibalAdapter) request(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	var r zibalReply
	call, err := gatewayPost(ctx, client, "request", c.BaseURL+"/v1/request", map[string]any{
		"merchant": c.Merchant, "amount": a.ProviderAmount, "callbackUrl": a.CallbackURL,
		"orderId": a.RequestToken, "description": a.Description,
	}, &r)
	if err != nil {
		return "", call, err
	}
	recordGatewayReply(&call, map[string]any{"result": r.Result, "trackId": r.TrackID}, r.Message, c.Merchant)
	if call.HTTPStatus != 200 || r.Result != 100 || r.TrackID <= 0 {
		call.CustomerMessage = zibalCustomerError(r.Result, r.Status, call.HTTPStatus)
		return "", call, errGatewayResponse
	}
	return strconv.FormatInt(r.TrackID, 10), call, nil
}

func (zibalAdapter) verify(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	track, _ := strconv.ParseInt(a.ResponseToken, 10, 64)
	var r zibalReply
	payload := map[string]any{"merchant": c.Merchant, "trackId": track}
	call, err := gatewayPost(ctx, client, "verify", c.BaseURL+"/v1/verify", payload, &r)
	if err != nil {
		return "", call, err
	}
	meta := map[string]any{"result": r.Result, "status": r.Status, "amount": r.Amount, "refNumber": r.Reference, "orderId": safeProviderMessage(r.OrderID, c.Merchant)}
	recordGatewayReply(&call, meta, r.Message, c.Merchant)
	if call.HTTPStatus != http.StatusOK || r.Result != 100 {
		call.CustomerMessage = zibalCustomerError(r.Result, r.Status, call.HTTPStatus)
	}
	if call.HTTPStatus != http.StatusOK {
		return "", call, errGatewayResponse
	}
	if r.Result == 202 {
		if r.Status == -1 || r.Status == 16 || r.Status == 2 {
			return "", call, errGatewayPending
		}
		return "", call, errGatewayDeclined
	}
	if reference := zibalVerifiedReference(c, a, r); reference != "" {
		return reference, call, nil
	}
	if (r.Result == 100 || r.Result == 201) && (r.Amount == 0 || r.Reference == "" || r.Reference == "0") {
		// Verify can return an abbreviated receipt after the transaction was already verified.
		var detail zibalReply
		inquiry, detailErr := gatewayPost(ctx, client, "inquiry", c.BaseURL+"/v1/inquiry", payload, &detail)
		inquiry.CustomerMessage = zibalCustomerError(detail.Result, detail.Status, inquiry.HTTPStatus)
		recordGatewayReply(&inquiry, map[string]any{"result": detail.Result, "status": detail.Status, "amount": detail.Amount, "refNumber": detail.Reference, "orderId": safeProviderMessage(detail.OrderID, c.Merchant)}, detail.Message, c.Merchant)
		call.Followup = &inquiry
		if detailErr == nil && inquiry.HTTPStatus == http.StatusOK && detail.Result == 100 && detail.Status == 1 {
			if reference := zibalVerifiedReference(c, a, detail); reference != "" {
				inquiry.CustomerMessage = ""
				call.CustomerMessage = ""
				return reference, call, nil
			}
		}
	}
	if r.Result == 100 || r.Result == 201 {
		call.CustomerMessage = "زیبال رسید قابل تطبیق با مبلغ و شناسهٔ سفارش برنگرداند."
	}
	return "", call, errGatewayResponse
}

func zibalVerifiedReference(c gatewayConnection, a *commerce.GatewayAttempt, r zibalReply) string {
	verified := r.Result == 100 && (r.Status == 1 || r.Status == 2) || r.Result == 201 && r.Status == 1
	if !verified || r.Amount != a.ProviderAmount || r.OrderID != a.RequestToken {
		return ""
	}
	if r.Reference != "" && r.Reference != "0" {
		return r.Reference.String()
	}
	// The test merchant can confirm a payment without issuing a bank reference.
	if c.Environment == "sandbox" && c.Merchant == "zibal" {
		return a.ResponseToken
	}
	return ""
}

func (zibalAdapter) redirect(c gatewayConnection, token string) string {
	return c.BaseURL + "/start/" + url.PathEscape(token)
}

type zarinpalData struct {
	Code      int         `json:"code"`
	Authority string      `json:"authority"`
	Reference json.Number `json:"ref_id"`
	Message   string      `json:"message"`
}

func (d *zarinpalData) UnmarshalJSON(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("[]")) {
		return nil
	}
	type data zarinpalData
	return json.Unmarshal(raw, (*data)(d))
}

type zarinpalReply struct {
	Data   zarinpalData    `json:"data"`
	Errors json.RawMessage `json:"errors"`
}

func (r zarinpalReply) failure() (int, string) {
	var failure struct {
		Code    int
		Message string
	}
	_ = json.Unmarshal(r.Errors, &failure)
	return failure.Code, failure.Message
}

func recordZarinpalReply(call *commerce.GatewayCall, r zarinpalReply, merchant string) {
	code, failureMessage := r.failure()
	message := r.Data.Message
	if message == "" {
		message = failureMessage
	}
	recordGatewayReply(call, map[string]any{"code": r.Data.Code, "authority": safeProviderMessage(r.Data.Authority, merchant), "ref_id": r.Data.Reference, "error_code": code}, message, merchant)
}

func (zarinpalAdapter) request(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	var r zarinpalReply
	call, err := gatewayPost(ctx, client, "request", c.BaseURL+"/request.json", map[string]any{
		"merchant_id": c.Merchant, "amount": a.ProviderAmount, "currency": string(c.Currency),
		"callback_url": a.CallbackURL, "description": a.Description,
		"metadata": map[string]any{"order_id": a.RequestToken, "auto_verify": c.AutoVerify},
	}, &r)
	if err != nil {
		return "", call, err
	}
	recordZarinpalReply(&call, r, c.Merchant)
	if call.HTTPStatus != 200 || r.Data.Code != 100 || len(r.Data.Authority) != 36 || strings.IndexFunc(r.Data.Authority, func(x rune) bool { return !(x >= '0' && x <= '9' || x >= 'a' && x <= 'z' || x >= 'A' && x <= 'Z') }) >= 0 {
		return "", call, errGatewayResponse
	}
	return r.Data.Authority, call, nil
}

func (zarinpalAdapter) verify(ctx context.Context, client *http.Client, c gatewayConnection, a *commerce.GatewayAttempt) (string, commerce.GatewayCall, error) {
	var r zarinpalReply
	call, err := gatewayPost(ctx, client, "verify", c.BaseURL+"/verify.json", map[string]any{
		"merchant_id": c.Merchant, "amount": a.ProviderAmount, "authority": a.ResponseToken,
	}, &r)
	if err != nil {
		return "", call, err
	}
	recordZarinpalReply(&call, r, c.Merchant)
	if code, _ := r.failure(); code == -51 {
		return "", call, errGatewayDeclined
	}
	if call.HTTPStatus != 200 || (r.Data.Code != 100 && r.Data.Code != 101) || r.Data.Reference == "" {
		return "", call, errGatewayResponse
	}
	return string(r.Data.Reference), call, nil
}

func (zarinpalAdapter) redirect(c gatewayConnection, token string) string {
	return strings.TrimSuffix(c.BaseURL, "/pg/v4/payment") + "/pg/StartPay/" + url.PathEscape(token)
}
