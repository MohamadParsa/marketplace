---
id: DELIVERY-FIN-STATEMENTS-20261218
title: گزارش ورود صورت‌حساب بانک و تسویهٔ ارائه‌دهنده
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-06, API-FIN-STATEMENTS-001]
approved_by: []
---

# گزارش ورود صورت‌حساب بانک و تسویهٔ ارائه‌دهنده

## خروجی

- preview و import برای JSON نرمال‌شده و CSV multipart
- شناسایی حساب/ارائه‌دهنده، واحد، تاریخ، مبلغ، مرجع، جهت و شناسهٔ batch
- گزارش سطرهای نامعتبر و duplicate
- dedup فایل با hash و dedup سطر با fingerprint
- ذخیرهٔ batch و سطرهای مبدأ بدون ایجاد posting یا تغییر سفارش/کیف پول

## شواهد

| بررسی | نتیجه |
| --- | --- |
| `go test ./...` در `apps/api` | موفق |
| `go vet ./...` در `apps/api` | موفق |
| build و lint `apps/finance-web` | موفق |
| تست preview، import، سطر نامعتبر، retry فایل و duplicate | موفق |
| اجرای API مالی و درخواست بدون نشست به `/finance/statements` | health پاسخ ۲۰۰ و مسیر صورت‌حساب پاسخ ۴۰۱ |

## محدودیت

تطبیق با مطالبات و ثبت وصول بانکی در #258 باقی می‌ماند. این سند در وضعیت `in-review` است و ورود دادهٔ واقعی انجام نشده است.
