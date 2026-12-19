---
id: API-FIN-STATEMENTS-001
title: قرارداد ورود صورت‌حساب بانک و تسویهٔ ارائه‌دهنده
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-06, API-FIN-BOOK-001, API-FIN-RECEIVABLES-001]
approved_by: []
---

# قرارداد ورود صورت‌حساب بانک و تسویهٔ ارائه‌دهنده

## هدف و مرز

این قرارداد batch و سطرهای فایل بانک یا گزارش تسویهٔ ارائه‌دهنده را برای بررسی مالی نگه می‌دارد. ورود فایل به‌خودی‌خود posting دفتر، تطبیق، سفارش یا کیف پول مشتری را تغییر نمی‌دهد.

## عملیات و دسترسی

| روش و مسیر | کاربرد | دسترسی |
| --- | --- | --- |
| `POST /finance/statements/preview` | اعتبارسنجی و پیش‌نمایش JSON یا CSV | `finance.record` |
| `POST /finance/statements/import` | ثبت batch و سطرهای معتبر/نامعتبر | `finance.record` |
| `GET /finance/statements` | خواندن batch و سطرهای مبدأ | `finance.read` |

CSV با ستون‌های `date`، `amount`، `reference` و `direction` پذیرفته می‌شود. ستون‌های اختیاری `external_id` و `provider_batch_id` هستند. JSON همان schema نرمال‌شده را با `rows` ارائه می‌کند.

## قواعد ورود

حساب برای منبع `bank` و شناسه ارائه‌دهنده برای منبع `provider` لازم است. واحد هر سطر باید با batch یکسان باشد. مبلغ مثبت، تاریخ، مرجع و جهت `in` یا `out` لازم‌اند. سطر نامعتبر در preview با `error_code` گزارش می‌شود.

hash فایل و fingerprint سطرها یکتایی را کنترل می‌کنند. بارگذاری دوبارهٔ همان فایل batch قبلی را برمی‌گرداند. سطر تکراری در فایل یا سابقه با وضعیت `duplicate` در preview دیده می‌شود و posting تازه‌ای نمی‌سازد. سطر و فایل مبدأ پس از import با شناسهٔ batch قابل ردیابی‌اند.

## موانع

تطبیق مطالبات با واریز بانک، ثبت قطعی posting و تغییر وضعیت وصول در #258 پیگیری می‌شود. اتصال مستقیم provider، OCR و فرمت‌های غیر CSV در این برش انتخاب نشده‌اند.
