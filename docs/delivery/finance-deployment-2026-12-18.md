---
id: DELIVERY-FIN-DEPLOYMENT-20261218
title: گزارش آماده‌سازی انتشار مستقل پنل مالی روی لیارا
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-12, API-FIN-DEPLOYMENT-001]
approved_by: []
---

# گزارش آماده‌سازی انتشار مستقل پنل مالی روی لیارا

## خروجی

- Docker image مشترک با build پنل مالی و سطح `WEB_SURFACE=finance`.
- مسیر مستقل `/app/finance` و manifest دیسک لاگ `deploy/liara/finance.json`.
- target مستقل `finance` در `deploy/liara/release.sh` و پشتیبانی `all` برای سه سطح.
- validator محیط و smoke verifier برای `finance` با کنترل نشست و API مالی بدون نشست.
- runbook محیط، secret، HTTPS، migration، backup/restore، لاگ و rollback در راهنمای Liara.

## شواهد

| بررسی | نتیجه |
| --- | --- |
| `node --test deploy/liara/check-env.test.mjs` | موفق |
| `node --test deploy/liara/verify-release.test.mjs` | موفق |
| `bash -n deploy/liara/release.sh` | موفق |
| build و lint `apps/finance-web` | موفق |
| `go test ./...` در `apps/api` | موفق |
| `go vet ./...` در `apps/api` | موفق |
| `git diff --check` | موفق |

## موارد حل‌نشده

app و دامنهٔ واقعی، DNS، ظرفیت/replica، secretهای محیطی، private network، اجرای migration، backup/restore و انتشار production هنوز انجام یا تأیید نشده‌اند. این deliverable فقط آماده‌سازی repository و runbook است و سند در وضعیت `in-review` باقی می‌ماند.
