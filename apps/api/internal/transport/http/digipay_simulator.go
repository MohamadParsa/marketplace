package httptransport

import (
	"html/template"
	"net/http"
	"net/url"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

var digipayTestPage = template.Must(template.New("digipay-simulation").Parse(`<!doctype html>
<html lang="fa" dir="rtl"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>شبیه‌ساز محلی دیجی‌پی</title>
<style>body{margin:0;background:#f0f3ff;color:#15264c;font:16px/1.8 Tahoma,sans-serif}
main{max-width:480px;margin:12vh auto;padding:24px;border-radius:20px;background:white;box-shadow:0 12px 45px #182f5522}
h1{font-size:23px;margin-top:0}form{display:flex;flex-wrap:wrap;gap:8px}button{border:1px solid #5363bd;border-radius:10px;padding:8px 14px;font:inherit;color:#253775;background:white;cursor:pointer}button:first-of-type{background:#3451d7;color:white}@media(max-width:600px){main{margin:12vh 14px}}</style>
<main><h1>شبیه‌ساز محلی دیجی‌پی</h1><p>این پرداخت آزمایشی است و پول واقعی جابه‌جا نمی‌شود.</p>
<h2>{{.PlanName}}</h2><p>مبلغ ارسالی <b dir="ltr">{{.AmountRial}}</b> ریال</p>
<form action="/payments/digipay/callback" method="post">
<input type="hidden" name="attempt" value="{{.Attempt}}"><input type="hidden" name="ticket" value="{{.Ticket}}">
<input type="hidden" name="plan" value="{{.Plan}}"><input type="hidden" name="type" value="{{.PurchaseType}}">
<input type="hidden" name="providerId" value="{{.ProviderID}}"><input type="hidden" name="amount" value="{{.AmountRial}}">
<button name="result" value="success">پرداخت موفق آزمایشی</button><button name="result" value="failure">پرداخت ناموفق</button>
<button name="result" value="unknown">نتیجه نامشخص</button><button name="result" value="cancel">انصراف</button>
</form></main></html>`))

func (h *CommerceHandler) DigipaySimulator(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !h.service.AllowDigipaySimulator(r.Host) {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		view, err := h.service.ReadDigipaySimulation(r.Context(), r.URL.Query().Get("attempt"), r.URL.Query().Get("ticket"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
		_ = digipayTestPage.Execute(w, view)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	for _, name := range []string{"attempt", "ticket", "plan", "type", "providerId", "amount", "result"} {
		if len(r.PostForm[name]) != 1 {
			writeError(w, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	in := backoffice.DigipaySimulationCallback{
		Attempt: r.PostForm.Get("attempt"), Ticket: r.PostForm.Get("ticket"), Plan: r.PostForm.Get("plan"),
		PurchaseType: r.PostForm.Get("type"), ProviderID: r.PostForm.Get("providerId"), AmountRial: r.PostForm.Get("amount"), Result: r.PostForm.Get("result"),
	}
	target, err := h.service.RecordDigipaySimulation(r.Context(), in)
	if target.OrderNumber == "" {
		commerceResult(w, r, nil, err)
		return
	}
	outcome := "returned"
	if err != nil {
		outcome = "verification-error"
	}
	http.Redirect(w, r, "/account/orders/"+target.OrderNumber+"?"+url.Values{"payment": {outcome}}.Encode(), http.StatusSeeOther)
}
