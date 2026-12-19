---
id: DELIVERY-FIN-OPERATIONS-20261218
title: گزارش قرارداد ورودی عملیات چریوا به مالی
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-03, API-FIN-OPERATIONS-001]
approved_by: []
---

# گزارش قرارداد ورودی عملیات چریوا به مالی

## خروجی

- مدل نسخه‌دار `finance.Operation` با شناسهٔ رویداد، نسخهٔ منبع، مرجع سفارش/قلم/فروشگاه، تلاش پرداخت، منبع پرداخت، مبلغ و تعداد.
- مسیر `POST /finance/operations` با مجوز `finance.record` و پاسخ `accepted` یا `pending`.
- پردازش یکتای `event_id`، تشخیص payload متفاوت، retry کنترل‌شده با `replay` و ثبت استثنای مرجع ناقص.
- projection مستقل از aggregate عملیاتی که سفارش، کیف پول یا گزارش را مستقیم تغییر نمی‌دهد.

## شواهد

| بررسی | نتیجه |
| --- | --- |
| `go test ./...` در `apps/api` | موفق |
| `go vet ./...` در `apps/api` | موفق |
| build و lint `apps/finance-web` | موفق |
| تست application و HTTP برای event پذیرفته، مرجع ناقص، retry و conflict | موفق |
| اجرای API مالی و درخواست بدون نشست به `/finance/operations` | health پاسخ ۲۰۰ و مسیر عملیات پاسخ ۴۰۱ |

## موارد حل‌نشده

اتصال واقعی بین سرویس‌ها، provider یا صف بیرونی، ثبت دفتر وجوه، کمیسیون و تسویه در این کار انتخاب نشده‌اند. وضعیت سند و کد `in-review` است و تأیید مالک برای `approved` ثبت نشده است.
