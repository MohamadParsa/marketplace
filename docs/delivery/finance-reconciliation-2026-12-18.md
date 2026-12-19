---
id: DELIVERY-FIN-RECONCILIATION-20261218
title: گزارش تطبیق مطالبات و وصول بانکی
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-07, API-FIN-RECONCILIATION-001]
approved_by: []
---

# گزارش تطبیق مطالبات و وصول بانکی

## خروجی

- پیشنهاد تطبیق بر اساس مرجع، درگاه/زیردرگاه و مبلغ
- تخصیص دستی immutable با ثبت‌کننده، زمان و دلیل
- پشتیبانی از وصول تجمیعی و وصول چندمرحله‌ای
- وضعیت‌های unmatched، partial، matched و exception با ماندهٔ قابل مشاهده
- کنترل تخصیص دوباره یا بیشتر از مانده
- نمایش تطبیق در پنل مالی بدون posting دفتر

## شواهد

| بررسی | نتیجه |
| --- | --- |
| `go test ./...` در `apps/api` | موفق |
| `go vet ./...` در `apps/api` | موفق |
| build و lint `apps/finance-web` | موفق |
| تست تخصیص بخشی، تجمیعی، retry و کنترل مانده | موفق |

## محدودیت

workflow نهایی برگشت، کسورات بانکی و تصمیم عملیاتی exception در این برش تکمیل نشده‌اند. سند `in-review` است.
