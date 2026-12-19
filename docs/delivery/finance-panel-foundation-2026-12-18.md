---
id: DELIVERY-FIN-FOUNDATION-20261218
title: گزارش برش پایهٔ پنل وب مالی
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-02, API-FIN-FOUNDATION-001]
approved_by: []
---

# گزارش برش پایهٔ پنل وب مالی

## دامنهٔ اجراشده

- frontend مستقل `apps/finance-web` با ورود رمز یا OTP آزمون، پوستهٔ RTL، نمای انتقال‌ها و دفتر نتایج قطعی.
- مسیرهای مستقل `/finance/auth/*`، `/finance/workspace` و `/finance/commands` در API مشترک.
- نقش `finance`، ادمین ارشد و مجوز `finance.read` در احراز هویت مالی سمت سرور.
- حفظ مرز داده از طریق use case و repository موجود؛ پنل مالی جدول‌های سفارش و کیف پول را مستقیم نمی‌نویسد.

## شواهد

| مورد | نتیجه |
| --- | --- |
| `go test ./...` در `apps/api` | موفق |
| `go vet ./...` در `apps/api` | موفق |
| `npm ci && npm run build && npm run lint` در `apps/finance-web` | موفق |
| `npm run build && npm run lint` در `apps/backoffice-web` | موفق |
| اجرای API با `WEB_SURFACE=finance` و بررسی `/health/ready` و `/` | پاسخ ۲۰۰ |
| `finance_surface_test.go` | ورود مالی، خواندن داده، اجرای فرمان مجاز و رد token/حساب مشاهده‌گر را بررسی می‌کند |

## اجرای محلی

```sh
cd apps/finance-web
npm ci
npm run build

cd ../api
APP_ENV=test WEB_SURFACE=finance WEB_ROOT=../finance-web/build PORT=8089 go run ./cmd/api
```

برای اجرای dev رابط، API را روی پورت 8089 اجرا کنید و `CHERRIVA_API_PROXY=http://localhost:8089 npm run dev -- --port 5198` را در `apps/finance-web` اجرا کنید.

## موارد حل‌نشده

این گزارش آماده‌بودن کل فاز مالی یا انتشار عمومی را اعلام نمی‌کند. دفتر وجوه، قرارداد ورودی عملیات، صورت‌حساب بانک، مغایرت، کمیسیون، تسویه، گزارش کامل و پایلوت به Issueهای #254 تا #264 وابسته‌اند. وضعیت سند و کد `in-review` است و تأیید مالک برای تبدیل آن به `approved` ثبت نشده است.
