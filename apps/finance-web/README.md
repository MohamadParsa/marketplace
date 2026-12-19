# پنل مالی چریوا

این frontend مستقل در همان monorepo برای برش #253 است و API مالی را از مسیر `/finance` مصرف می‌کند. داده‌های این برش ساختگی و محلی هستند.

برای آماده‌سازی انتشار مستقل روی Liara، image مشترک ریشهٔ مخزن با `WEB_SURFACE=finance` ساخته می‌شود و manifest آن در [`deploy/liara/finance.json`](../../deploy/liara/finance.json) است. دستور آماده‌سازی فقط این سطح را منتشر می‌کند:

```sh
bash deploy/liara/release.sh finance --build-only
```

نام app و دامنهٔ مالی در runbook پیشنهادی هستند و پیش از اجرای واقعی باید در Console و DNS تأیید شوند.

```sh
npm ci
npm run build
CHERRIVA_API_PROXY=http://localhost:8089 npm run dev -- --port 5198
```

برای اجرای کامل API، در `apps/api` مقدارهای زیر را تنظیم کنید:

```sh
APP_ENV=test WEB_SURFACE=finance WEB_ROOT=../finance-web/build PORT=8089 go run ./cmd/api
```
