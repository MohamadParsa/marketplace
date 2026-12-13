package backoffice

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

var zibalStatusMessages = map[int]string{
	-2: "درگاه با خطای داخلی روبه‌رو شد.", -1: "درگاه هنوز پرداختی ثبت نکرده است.",
	2: "پرداخت ثبت شده ولی هنوز تأیید نشده است.", 3: "پرداخت توسط کاربر لغو شد.", 4: "شماره کارت معتبر نیست.",
	5: "موجودی کارت کافی نیست.", 6: "رمز واردشده اشتباه است.", 7: "تعداد تلاش‌ها بیش از حد مجاز است.",
	8: "تعداد خرید اینترنتی روزانه بیش از سقف مجاز است.", 9: "مبلغ خرید اینترنتی روزانه بیش از سقف مجاز است.",
	10: "صادرکنندهٔ کارت معتبر نیست.", 11: "شبکهٔ پرداخت با خطا روبه‌رو شد.", 12: "کارت در دسترس نیست.",
	15: "وجه تراکنش مسترد شده است.", 16: "وجه تراکنش در حال استرداد است.", 18: "تراکنش برگشت خورده است.", 21: "پذیرنده معتبر نیست.",
}

var zibalResultMessages = map[int]string{
	102: "درگاه پذیرنده پیدا نشد.", 103: "درگاه پذیرنده غیرفعال است.", 104: "شناسهٔ پذیرنده معتبر نیست.",
	105: "مبلغ کمتر از حداقل مجاز زیبال است.", 106: "آدرس بازگشت با دامنهٔ ثبت‌شدهٔ پذیرنده مطابقت ندارد.",
	107: "تنظیم درصد تسهیم معتبر نیست.", 108: "یکی از ذی‌نفعان تسهیم معتبر نیست.", 109: "یکی از ذی‌نفعان تسهیم غیرفعال است.",
	110: "پرداخت‌کنندهٔ کارمزد مشخص نیست.", 111: "مجموع سهم‌ها با مبلغ پرداخت برابر نیست.",
	112: "موجودی کیف پول کارمزد پذیرنده کافی نیست.", 113: "مبلغ از سقف مجاز درگاه بیشتر است.",
	114: "کد ملی ارسالی را درگاه نپذیرفت.", 115: "IP خروجی سرور در پنل زیبال مجاز نشده است.",
	116: "تنظیم حالت کارمزد نامعتبر است.", 117: "آدرس بازگشت بلندتر از سقف مجاز است.", 118: "ساختار اطلاعات تسهیم معتبر نیست.",
	140: "آدرس بازگشت ارسال نشده است.", 141: "سهم ذی‌نفع برای کسر کارمزد کافی نیست.",
	201: "درگاه تأیید قبلی را اعلام کرد اما رسید معتبر این پرداخت در دسترس نیست.",
	202: "طبق اعلام زیبال، پرداخت انجام نشده یا ناموفق بوده است.", 203: "شناسهٔ پیگیری زیبال معتبر نیست.",
}

func zibalCustomerError(code, status, httpCode int) string {
	if code == 202 || code == 100 {
		if message := zibalStatusMessages[status]; message != "" {
			return fmt.Sprintf("زیبال: %s (وضعیت %d)", message, status)
		}
	}
	if message := zibalResultMessages[code]; message != "" {
		return fmt.Sprintf("زیبال: %s (کد %d)", message, code)
	}
	if code != 0 && code != 100 {
		return fmt.Sprintf("زیبال پاسخ ناموفق داد (کد %d).", code)
	}
	if httpCode != 0 && httpCode != 200 {
		return fmt.Sprintf("زیبال پاسخ معتبر نداد (HTTP %d).", httpCode)
	}
	return "پاسخ زیبال کامل یا قابل تأیید نبود."
}

var zarinpalErrorMessages = map[int]string{
	-9: "اطلاعات درخواست پرداخت معتبر نیست.", -10: "شناسهٔ پذیرنده یا IP سرور معتبر نیست.",
	-11: "درگاه پذیرنده غیرفعال است.", -12: "تعداد تلاش‌ها بیش از حد مجاز است.",
	-13: "درگاه پذیرنده محدودیت تراکنش دارد.", -14: "دامنهٔ بازگشت با دامنهٔ درگاه مطابقت ندارد.",
	-15: "درگاه پذیرنده تعلیق شده است.", -16: "سطح تأیید پذیرنده کافی نیست.",
	-17: "سطح پذیرنده برای این تراکنش محدودیت دارد.", -18: "نشانی ارجاع با دامنهٔ درگاه مطابقت ندارد.",
	-19: "امکان ایجاد تراکنش برای این درگاه وجود ندارد.", -40: "مدت اعتبار درخواست پرداخت معتبر نیست.",
	-41: "مبلغ از سقف مجاز درگاه بیشتر است.", -50: "مبلغ پرداخت‌شده با مبلغ مورد انتظار مطابقت ندارد.",
	-51: "زرین‌پال پرداخت را ناموفق اعلام کرد.", -52: "درگاه با خطای داخلی روبه‌رو شد.",
	-53: "پرداخت متعلق به این پذیرنده نیست.", -54: "شناسهٔ پرداخت معتبر نیست.",
	-55: "تراکنش موردنظر پیدا نشد.",
}

func zarinpalCustomerError(call commerce.GatewayCall) string {
	var response struct {
		Code      int `json:"code"`
		ErrorCode int `json:"error_code"`
	}
	if json.Unmarshal([]byte(call.Response), &response) == nil {
		code := response.ErrorCode
		if code == 0 {
			code = response.Code
		}
		if code != 0 && code != 100 && code != 101 {
			message := zarinpalErrorMessages[code]
			if message == "" {
				message = "درگاه پاسخ ناموفق داد."
			}
			return fmt.Sprintf("%s (کد %d)", message, code)
		}
	}
	if call.HTTPStatus != 0 && call.HTTPStatus != 200 {
		return fmt.Sprintf("پاسخ معتبر از زرین‌پال دریافت نشد (HTTP %d).", call.HTTPStatus)
	}
	return ""
}

func annotateGatewayError(call *commerce.GatewayCall, err error) {
	if err == nil {
		return
	}
	last := call
	if last.Followup != nil {
		last = last.Followup
	}
	if last.Message == "" {
		last.Message = err.Error()
	}
	if last.CustomerMessage != "" {
		return
	}
	switch {
	case errors.Is(err, errGatewayTransport):
		last.CustomerMessage = "ارتباط با درگاه قطع شد. نتیجهٔ پرداخت را بررسی کنید."
	case errors.Is(err, errGatewayPending):
		last.CustomerMessage = "نتیجهٔ پرداخت هنوز قطعی نیست."
	case errors.Is(err, errGatewayDeclined):
		last.CustomerMessage = "درگاه پرداخت را ناموفق اعلام کرد."
	default:
		last.CustomerMessage = "پاسخ درگاه معتبر نبود و پرداخت تأیید نشد."
	}
}

func gatewayCustomerMessage(a commerce.PaymentAttempt) string {
	if a.Gateway == nil || a.Status == "paid" || a.Status == "paid-credit" {
		return ""
	}
	if a.Status == "paid-external-review" {
		return "درگاه تراکنش را تأیید کرد، اما سفارش نیاز به بررسی دارد. دوباره پرداخت نکنید."
	}
	for i := len(a.Gateway.Calls) - 1; i >= 0; i-- {
		call := a.Gateway.Calls[i]
		if a.Gateway.Provider == "zarinpal" {
			if message := zarinpalCustomerError(call); message != "" {
				return message
			}
		}
		if call.CustomerMessage != "" {
			return call.CustomerMessage
		}
	}
	return ""
}
