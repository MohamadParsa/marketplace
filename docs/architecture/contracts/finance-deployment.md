---
id: API-FIN-DEPLOYMENT-001
title: قرارداد آماده‌سازی انتشار مستقل پنل مالی روی لیارا
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-12, API-FIN-FOUNDATION-001]
approved_by: []
---

# قرارداد آماده‌سازی انتشار مستقل پنل مالی روی لیارا

## هدف و مرز

این قرارداد الگوی build و release مستقل پنل مالی را در monorepo مشخص می‌کند. image جاری از ریشهٔ مخزن، API و سه frontend را می‌سازد و با `WEB_SURFACE=finance` فقط پنل مالی را از `/app/finance` سرو می‌کند. مقصد پیشنهادی `marketplace-finance-review` و دامنهٔ پیشنهادی `https://finance.cherriva.ir` هستند و تا تأیید Console/DNS انتخاب قطعی نیستند.

این برش ساخت زیرساخت، ایجاد app واقعی، DNS واقعی یا انتشار production انجام نمی‌دهد. migration، backup/restore و smoke test در runbook آماده‌اند و اجرای واقعی آن‌ها به محیط staging و مجوز انتشار وابسته است.

## build و release

| جزء | مقدار |
| --- | --- |
| image | `deploy/liara/Dockerfile` با context ریشهٔ مخزن |
| سطح مالی | `WEB_SURFACE=finance` و `WEB_ROOT=/app/finance` |
| frontend | `apps/finance-web` با `npm ci` و `npm run build` |
| API | `cmd/api` و healthهای `/health/live` و `/health/ready` |
| manifest | `deploy/liara/finance.json` با دیسک خصوصی `operation-logs` |
| فرمان مستقل | `bash deploy/liara/release.sh finance` |
| فرمان همه سطوح | `bash deploy/liara/release.sh all` با همان SHA برای storefront، backoffice و finance |

`release.sh finance` پیش از deploy فقط environment همان app را با validator بررسی می‌کند. `APP_ENV=production`، `DATABASE_URL`، تنظیم SMS، `PORT=8080`، bind مجاز و فرمت کلیدهای محیطی کنترل می‌شوند. secret در image، build-arg، `VITE_*` یا log قرار نمی‌گیرد.

## دامنه، HTTPS و نشست

دامنهٔ مالی باید پس از ایجاد app در Console به آن متصل، DNS آن طبق مقصد رسمی Liara تنظیم و HTTPS آن با smoke test بررسی شود. نشست مالی با مسیرهای `/finance/auth/*` و مجوزهای سمت سرور API کار می‌کند. build مالی از cookie عمومی storefront یا مسیر backoffice مجوز نمی‌گیرد. محیط مالی باید originهای مجاز، Secure/HttpOnly cookie و private API access را در staging بررسی کند.

## migration، backup و rollback

قبل از اولین release باید backup کامل DB و restore ایزوله ثبت شود. migration همان SHA release با `/migrate -dir /app/migrations` از یک job مدیریتی امن اجرا می‌شود و `release.sh` آن را خودکار اجرا نمی‌کند. برگشت image جای rollback دیتابیس نیست و migration مالی بدون تصمیم مالک down نمی‌شود. app مالی و دو app دیگر می‌توانند جداگانه release یا rollback شوند، اما همه باید schema سازگار با API مشترک داشته باشند.

## smoke و شواهد

`verify-release.mjs` برای سطح finance این موارد را کنترل می‌کند: `release.json` با commit/surface/mode، readiness، asset ورود، `401` برای `/finance/auth/session`، `/finance/workspace` و `/finance/commission-rates`. پس از آن در staging باید ورود مالی، خواندن workspace، گزارش، دفتر، وصول و مسیرهای بدون نشست بررسی و شواهد release ثبت شوند.

## پرسش‌ها و تصمیم‌ها

نام نهایی app، دامنه و DNS، ظرفیت/replica، originهای نهایی، مسیر private network، زمان migration و مالک اجرای backup/restore هنوز تصمیم اجرایی می‌خواهند. سند در وضعیت `in-review` باقی می‌ماند و انتشار واقعی را اعلام نمی‌کند.
