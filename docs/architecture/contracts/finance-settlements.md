---
id: API-FIN-SETTLEMENTS-001
title: قرارداد اسناد تسویهٔ فروشنده، وصول کمیسیون و پرداخت پورسانت
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-10, API-FIN-RECONCILIATION-001, API-FIN-COMMISSIONS-001, API-FIN-INTERNAL-COMMISSIONS-001]
approved_by: []
---

# قرارداد اسناد تسویهٔ فروشنده، وصول کمیسیون و پرداخت پورسانت

## هدف و مرز

این قرارداد سه نوع سند `seller_payout`، `seller_commission_collection` و `internal_commission_payout` را با تخصیص به منشأ و پرداخت جدا ثبت می‌کند. سند می‌تواند پیش‌نویس، تأییدشده، تسویهٔ جزئی یا تسویه‌شده باشد. انتقال بانکی خودکار و posting دفتر وجوه در این برش انجام نمی‌شود.

## عملیات و دسترسی

| روش و مسیر | کاربرد | دسترسی |
| --- | --- | --- |
| `GET /finance/settlements` | خواندن اسناد و پرداخت‌های ثبت‌شده | `finance.read` |
| `POST /finance/settlements` | ایجاد سند پیش‌نویس با خطوط منشأ | `finance.record` |
| `POST /finance/settlements/{id}/approve` | تأیید سند | `finance.approve` |
| `POST /finance/settlements/{id}/payments` | ثبت پرداخت بیرونی یا تهاتر با مرجع | `finance.record` |

## مدل سند

هر خط سند `source_type`، `source_id`، مبلغ منشأ و مبلغ تخصیص‌یافته را نگه می‌دارد. مبلغ کل از جمع خطوط ساخته می‌شود. تخصیص‌های قبلی همان منشأ از مبلغ قابل تخصیص کم می‌شوند تا تسویهٔ تکراری یا بیشتر از بدهی ثبت نشود.

| فیلد | نوع | معنا |
| --- | --- | --- |
| `kind` | string | `seller_payout`، `seller_commission_collection` یا `internal_commission_payout` |
| `party_id` | string | شناسهٔ فروشگاه یا شخص دریافت‌کننده/بدهکار |
| `source_type`, `source_id` | string | قلم سفارش، commission calculation یا adjustment منشأ |
| `source_amount`, `amount` | integer | مبلغ منشأ و مبلغ تخصیص‌یافته |
| `status` | string | `draft`، `approved`، `partial` یا `settled` |
| `mode` | string | `external`، `offset` یا `mixed` در payment |
| `external_reference` | string | مرجع پرداخت بیرونی، برای مبلغ بانکی الزامی |
| `policy_reference` | string | مرجع تصمیم تهاتر، برای offset الزامی |

## قواعد پرداخت و تهاتر

- ایجاد سند فقط پیش‌نویس است. تأیید با مجوز `finance.approve` و نسخهٔ سند انجام می‌شود.
- پرداخت بیرونی فقط با `external_reference` ثبت می‌شود و به بانک یا provider متصل نمی‌شود.
- تهاتر فقط وقتی ثبت می‌شود که caller مقدار `offset_approved=true` و `policy_reference` بدهد. مبلغ بیرونی و مبلغ تهاتر جدا snapshot می‌شوند.
- پرداخت جزئی وضعیت `partial` و ماندهٔ مثبت نگه می‌دارد. پرداخت نهایی وضعیت `settled` می‌سازد.
- retry با idempotency یکسان رکورد تکراری نمی‌سازد. همان کلید با payload متفاوت conflict است.
- commission داخلی با `debt_status=pending_policy` قابل تسویه نیست. انتخاب مالک برای شرط استحقاق باید پیش از پرداخت ثبت شود.
- سند و payment به‌صورت projection مستقل ذخیره می‌شوند. هیچ پرداختی به‌عنوان واریز بانکی مستقل دوباره ثبت نمی‌شود.

## خطاها

| شناسه خطا | شرط وقوع | پاسخ / وضعیت |
| --- | --- | --- |
| `invalid_request` | kind، mode، مبلغ، مرجع یا نسخه نامعتبر | ۴۰۰ |
| `forbidden` | نبود مجوز ثبت یا تأیید | ۴۰۳ |
| `not_found` | منشأ یا سند پیدا نشود | ۴۰۴ |
| `state_conflict` | تخصیص بیش از مانده، نسخهٔ قدیمی، تهاتر بدون سیاست یا duplicate متعارض | ۴۰۹ |

## نمونه و پذیرش

یک سند سهم فروشگاه با مبلغ ۶۰۰٬۰۰۰ ایجاد و تأیید می‌شود. پرداخت بانکی ۴۰۰٬۰۰۰ با مرجع ساختگی ثبت می‌شود و سند `partial` با ماندهٔ ۲۰۰٬۰۰۰ می‌ماند. سپس تهاتر صریح ۲۰۰٬۰۰۰ با مرجع سیاستی ثبت و سند `settled` می‌شود. retry پرداخت دوم یک payment جدید نمی‌سازد. پرداخت پورسانت داخلی دارای `pending_policy` رد می‌شود.

## پرسش‌ها و تصمیم‌ها

زمان و اختیار تأیید عملیات مالی، سیاست کسر یا تهاتر و شرایط نهایی بدهی پس از استرداد هنوز تصمیم مالک می‌خواهند. انتقال بانکی خودکار در این قرارداد انتخاب نشده است و سند در وضعیت `in-review` باقی می‌ماند.
