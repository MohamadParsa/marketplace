package backoffice

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type onlineRefundResult struct{ status, reference string }

func hasOnlineRefundAdapter(provider string) bool {
	return provider == digipayProvider || provider == torobPayProvider
}

func onlineRefundEligible(w *Workspace, p *commerce.Purchase, a *commerce.PaymentAttempt, f commerce.PaymentRefund, q *commerce.Quote) bool {
	amount := f.GatewayToWallet
	if amount <= 0 || amount > a.Amount+a.Gateway.Markup {
		return false
	}
	g := a.Gateway
	switch g.Provider {
	case digipayProvider:
		return g.Connection.Values["environment"] == digipaySimulation || g.Connection.Values["environment"] == gatewayLocalLive &&
			g.Plan == "loan" && digipayIdentifier.MatchString(g.TrackingCode)
	case torobPayProvider:
		mode, _, _ := torobRefundRequest(w, p, a, q, f, amount)
		return mode != "" && (g.Connection.Values["environment"] == torobPaySimulation || g.ResponseToken != "")
	}
	return false
}

func (s *Service) gatewayRefundResult(ctx context.Context, w Workspace, p *commerce.Purchase, a *commerce.PaymentAttempt, f commerce.PaymentRefund, submit bool) onlineRefundResult {
	pending := onlineRefundResult{status: "pending"}
	environment := a.Gateway.Connection.Values["environment"]
	if environment == digipaySimulation || environment == torobPaySimulation {
		if s.digipaySimulationAllowed() {
			return onlineRefundResult{status: "completed", reference: "TEST-" + hashToken(f.ID)[:24]}
		}
		return pending
	}
	conn, err := s.paymentConnection(a.Gateway.Connection)
	if err != nil {
		if submit {
			return onlineRefundResult{status: "failed"}
		}
		return pending
	}
	switch a.Gateway.Provider {
	case digipayProvider:
		return digipayRefund(ctx, s.checkoutHTTP(), conn, a, f, submit)
	case torobPayProvider:
		return torobPayRefund(ctx, s.checkoutHTTP(), conn, &w, p, a, f, submit)
	}
	return pending
}

func digipayRefund(ctx context.Context, client *http.Client, conn gatewayConnection, a *commerce.PaymentAttempt, f commerce.PaymentRefund, submit bool) onlineRefundResult {
	pending := onlineRefundResult{status: "pending"}
	// The enabled real checkout plan is Credit (loan). Do not use the payment-gateway response enumeration as the refund type.
	if a.Gateway.Plan != "loan" || !digipayIdentifier.MatchString(a.Gateway.TrackingCode) {
		return pending
	}
	token, _, err := digipayAccessToken(ctx, client, conn)
	if err != nil {
		if submit {
			return onlineRefundResult{status: "failed"}
		}
		return pending
	}
	id := "refund-" + hashToken(f.ID)[:32]
	const query = "?type=5"
	if submit {
		payload, _ := json.Marshal(map[string]any{"providerId": id, "amount": int64(f.OnlineAmount), "saleTrackingCode": a.Gateway.TrackingCode})
		if req, err := http.NewRequestWithContext(ctx, http.MethodPost, conn.BaseURL+"/refunds"+query, bytes.NewReader(payload)); err == nil {
			addDigipayRefundHeaders(req, token)
			var ack struct {
				TrackingCode string `json:"trackingCode"`
			}
			call := commerce.GatewayCall{}
			if digipayDo(client, req, &call, &ack) == nil && call.HTTPStatus == http.StatusOK && digipayIdentifier.MatchString(ack.TrackingCode) {
				pending.reference = ack.TrackingCode
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.BaseURL+"/refunds/"+url.PathEscape(id)+query, nil)
	if err != nil {
		return pending
	}
	addDigipayRefundHeaders(req, token)
	var reply struct {
		ProviderID   string `json:"providerId"`
		TrackingCode string `json:"trackingCode"`
		Status       *int   `json:"status"`
		Result       struct {
			Status *int `json:"status"`
		} `json:"result"`
	}
	call := commerce.GatewayCall{}
	if digipayDo(client, req, &call, &reply) != nil || call.HTTPStatus != http.StatusOK || reply.ProviderID != id ||
		reply.Result.Status == nil || *reply.Result.Status != 0 || reply.Status == nil || !digipayIdentifier.MatchString(reply.TrackingCode) {
		return pending
	}
	switch *reply.Status {
	case 0:
		return onlineRefundResult{status: "completed", reference: reply.TrackingCode}
	case 1:
		return onlineRefundResult{status: "failed", reference: reply.TrackingCode}
	default:
		return onlineRefundResult{status: "pending", reference: reply.TrackingCode}
	}
}

func addDigipayRefundHeaders(req *http.Request, token string) {
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Agent", "WEB")
	req.Header.Set("Digipay-Version", digipayProtocolVersion)
}

func torobRefundRequest(w *Workspace, p *commerce.Purchase, a *commerce.PaymentAttempt, q *commerce.Quote, f commerce.PaymentRefund, amount commerce.Amount) (string, int64, map[string]any) {
	if q == nil || amount <= 0 {
		return "", 0, nil
	}
	oldOnline := commerce.Amount(0)
	counts := map[string]int{}
	remove := func(adjustments []commerce.RefundAdjustment) bool {
		for _, line := range adjustments {
			_, item, err := sourceOrderItem(w, line.OrderID, line.ItemID)
			if err != nil || len(line.UnitIndices) == 0 {
				return false
			}
			counts[item.OfferID] += len(line.UnitIndices)
		}
		return true
	}
	priorAdjustments := true
	for _, prior := range w.Commerce.PaymentRefunds {
		if prior.PurchaseID == p.ID && prior.Status == "completed" && prior.AttemptID == a.ID && prior.OnlineAmount > 0 {
			oldOnline += prior.OnlineAmount
			priorAdjustments = remove(prior.Result.Adjustments) && priorAdjustments
		}
	}
	remaining := commerce.Amount(a.Gateway.ProviderAmount) - oldOnline - amount
	if remaining == 0 {
		return "cancel", 0, map[string]any{"paymentToken": a.Gateway.ResponseToken}
	}
	if remaining < 0 || q.Discount != nil && q.Discount.Amount != 0 || a.Gateway.Markup != 0 || !priorAdjustments || !remove(f.Result.Adjustments) {
		return "", 0, nil
	}
	original := torobPayOrder(w, q, p, a.Gateway)
	carts, ok := original["cartList"].([]map[string]any)
	if !ok || len(carts) != 1 {
		return "", 0, nil
	}
	cart := carts[0]
	items, ok := cart["cartItems"].([]map[string]any)
	if !ok {
		return "", 0, nil
	}
	shipping, ok := cart["shippingAmount"].(int64)
	if !ok {
		return "", 0, nil
	}
	total := shipping
	kept := make([]map[string]any, 0, len(items))
	for _, item := range items {
		id := item["id"].(string)
		count := item["count"].(int) - counts[id]
		if count < 0 {
			return "", 0, nil
		}
		if count == 0 {
			continue
		}
		item["count"] = count
		total += int64(count) * item["amount"].(int64)
		kept = append(kept, item)
	}
	if len(kept) == 0 || total != int64(remaining) {
		return "", 0, nil
	}
	cart["totalAmount"], cart["cartItems"] = total, kept
	mode := a.Gateway.Connection.Values["payment_type"]
	if strings.TrimSpace(mode) == "" {
		mode = "ONLINE_CREDIT"
	}
	return "update", total, map[string]any{"paymentToken": a.Gateway.ResponseToken, "amount": total, "paymentMethodTypeDto": mode, "cartList": carts}
}

func torobPayRefund(ctx context.Context, client *http.Client, conn gatewayConnection, w *Workspace, p *commerce.Purchase, a *commerce.PaymentAttempt, f commerce.PaymentRefund, submit bool) onlineRefundResult {
	pending := onlineRefundResult{status: "pending"}
	mode, target := f.ProviderAction, f.ProviderTarget
	var body map[string]any
	if submit || mode == "" {
		computedMode, computedTarget, computedBody := torobRefundRequest(w, p, a, findQuote(w.Commerce, p.QuoteID), f, f.OnlineAmount)
		if mode != "" && (computedMode != mode || computedTarget != target) {
			return onlineRefundResult{status: "failed"}
		}
		mode, target, body = computedMode, computedTarget, computedBody
	}
	if mode == "" {
		if submit {
			return onlineRefundResult{status: "failed"}
		}
		return pending
	}
	token, _, err := torobPayAccess(ctx, client, conn)
	if err != nil {
		if submit {
			return onlineRefundResult{status: "failed"}
		}
		return pending
	}
	const prefix = "/api/online/payment/v1/"
	var rejection bool
	if submit {
		reply, call, err := torobPayJSON(ctx, client, conn, "refund", http.MethodPost, prefix+mode, token, nil, body, map[string]any{"paymentToken": "<PAYMENT_TOKEN>", "amount": target})
		if err == nil && reply.Response.TransactionID == a.Gateway.RequestToken {
			pending.reference = reply.Response.TransactionID
		}
		code := string(reply.Error.Code)
		if code == "" {
			code = string(reply.ErrorData.ErrorCode)
		}
		rejection = call.HTTPStatus == http.StatusBadRequest && (code == "1016" || code == "1053" || code == "1054")
	}
	state, _, err := torobPayJSON(ctx, client, conn, "refund-inquiry", http.MethodGet, prefix+"status", token, url.Values{"paymentToken": {a.Gateway.ResponseToken}}, nil, nil)
	if err != nil || state.Response.TransactionID != a.Gateway.RequestToken {
		return pending
	}
	if mode == "cancel" && state.Response.Status == "REVERT" ||
		mode == "update" && state.Response.Status == "SETTLE" && state.Response.Amount == target {
		return onlineRefundResult{status: "completed", reference: state.Response.TransactionID}
	}
	if rejection && state.Response.Status == "SETTLE" && state.Response.Amount > target {
		return onlineRefundResult{status: "failed"}
	}
	return pending
}
