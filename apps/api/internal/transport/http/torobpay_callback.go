package httptransport

import (
	"html/template"
	"mime"
	"net/http"
)

func (h *CommerceHandler) TorobPayCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	content, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	query := r.URL.Query()
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if len(query["attempt"]) != 1 || content != "application/x-www-form-urlencoded" || r.ParseForm() != nil ||
		len(r.PostForm["transactionId"]) != 1 || len(r.PostForm["state"]) != 1 || len(r.PostForm["amount"]) != 1 {
		http.Redirect(w, r, "/cart?payment=verification-error", http.StatusSeeOther)
		return
	}
	result, _ := h.service.RecordTorobPayCallback(r.Context(), query.Get("attempt"), r.Host, r.PostForm.Get("transactionId"), r.PostForm.Get("state"), r.PostForm.Get("amount"))
	if result.OrderNumber == "" {
		http.Redirect(w, r, "/cart?payment=verification-error", http.StatusSeeOther)
		return
	}
	h.redirectToOrderPaymentResult(w, r, result, query.Get("attempt"))
}

var torobPayTestPage = template.Must(template.New("torobpay-test").Parse(`<!doctype html>
<html lang="fa" dir="rtl"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>شبیه‌ساز محلی ترب‌پی</title>
<style>body{margin:0;background:#fff2f3;color:#421321;font:16px/1.8 Tahoma,sans-serif}
main{max-width:480px;margin:12vh auto;padding:24px;border-radius:20px;background:#fff;box-shadow:0 12px 40px #370c1522}
button{font:inherit;border:1px solid #a01934;border-radius:10px;padding:8px 14px;background:white;color:#861932;cursor:pointer;margin:4px}
button:first-of-type{background:#a01934;color:white}@media(max-width:600px){main{margin:12vh 14px}}</style>
<main><h1>شبیه‌ساز محلی ترب‌پی</h1><p>این پرداخت آزمایشی است و پول واقعی جابه‌جا نمی‌شود.</p>
<p>مبلغ ارسالی <b dir="ltr">{{.AmountRial}}</b> ریال</p>
<form action="/payments/torobpay/test" method="post">
<input type="hidden" name="attempt" value="{{.Attempt}}"><input type="hidden" name="ticket" value="{{.Ticket}}">
<button name="result" value="success">پرداخت موفق آزمایشی</button>
<button name="result" value="failure">پرداخت ناموفق آزمایشی</button>
</form></main></html>`))

func (h *CommerceHandler) TorobPaySimulator(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !h.service.AllowDigipaySimulator(r.Host) {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		view, err := h.service.ReadTorobPaySimulation(r.Context(), r.URL.Query().Get("attempt"), r.URL.Query().Get("ticket"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
		_ = torobPayTestPage.Execute(w, view)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil || len(r.PostForm["attempt"]) != 1 || len(r.PostForm["ticket"]) != 1 || len(r.PostForm["result"]) != 1 {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	result, err := h.service.RecordTorobPaySimulation(r.Context(), r.PostForm.Get("attempt"), r.PostForm.Get("ticket"), r.PostForm.Get("result"))
	if err != nil || result.OrderNumber == "" {
		commerceResult(w, r, nil, err)
		return
	}
	h.redirectToOrderPaymentResult(w, r, result, r.PostForm.Get("attempt"))
}
