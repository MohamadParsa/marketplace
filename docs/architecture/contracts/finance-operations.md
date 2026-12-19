---
id: API-FIN-OPERATIONS-001
title: قرارداد ورودی عملیات چریوا به مالی
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-03, API-FIN-FOUNDATION-001]
approved_by: []
---

# قرارداد ورودی عملیات چریوا به مالی

## هدف و طرف‌ها

این قرارداد، projection مالیِ رویدادهای عملیاتی چریوا را ثبت می‌کند. منبع رویداد `cherriva` است و مالی شناسهٔ رویداد، نسخه و رابطهٔ آن را نگه می‌دارد. ثبت این projection، سفارش، کیف پول، پرداخت یا درخواست گزارش را تغییر نمی‌دهد.

## عملیات و دسترسی

| روش و مسیر | کاربرد | دسترسی |
| --- | --- | --- |
| `POST /finance/operations` | دریافت رویداد نسخه‌دار داخلی | نشست مالی با نقش `finance`، ادمین ارشد یا مجوز `finance.record` |
| `GET /finance/workspace` | خواندن رویدادهای پذیرفته و در انتظار | مجوز مالی خواندن |

این مسیر برای ارتباط داخلی نسخهٔ آزمون است و انتخاب message broker یا provider از آن نتیجه نمی‌شود. مرجع عملیاتی و مرجع مالی دو شناسهٔ جدا دارند.

## schema ورودی

| فیلد | نوع | معنا |
| --- | --- | --- |
| `schema_version` | integer | نسخهٔ قرارداد، فعلاً `1` |
| `event_id` | string | شناسهٔ یکتای رویداد در منبع |
| `event_type` | string | `order.placed`، `order.cancelled`، `payment.succeeded`، `payment.failed`، `refund.created` یا `replacement.linked` |
| `source` | string | فعلاً `cherriva` |
| `source_version` | integer | نسخهٔ aggregate یا قرارداد در منبع |
| `order_id`, `purchase_id`, `item_id`, `store_id` | string | رابطهٔ سفارش، خرید، قلم و فروشگاه |
| `quote_id`, `payment_attempt_id`, `transfer_id` | string | رابطهٔ quote، تلاش پرداخت و سند انتقال در صورت وجود |
| `payment_source` | string | منبع مستقل پرداخت، بدون ادغام شارژ کیف پول و پرداخت سفارش |
| `gateway_id`, `sub_gateway_id` | string | درگاه و زیردرگاه سهم پرداخت |
| `currency`, `amount` | string, integer | واحد و مبلغ صحیح در واحد منبع |
| `sale_unit_amount`, `quantity` | integer | مبلغ فروش ثبت‌شده و تعداد مشمول در سطح قلم |
| `purchase_cost_unit_amount` | nullable integer | بهای تأمین اختیاری همان snapshot، بدون محاسبهٔ کمیسیون |
| `occurred_at` | ISO 8601 | زمان رخداد در منبع |
| `replay` | boolean | بازپردازش کنترل‌شدهٔ رکورد `pending` با همان payload |

## رفتار پردازش

رکورد با `event_id` یکتا است. retry با payload یکسان، نتیجهٔ قبلی را با `replayed: true` برمی‌گرداند. همان شناسه با payload متفاوت `409 operation_conflict` است. اگر مرجع سفارش، قلم، خرید، فروشگاه یا تلاش پرداخت هنوز موجود نباشد، رکورد حذف نمی‌شود و با وضعیت `pending` و `exception_code` قابل رسیدگی نگه داشته می‌شود. ارسال دوباره با `replay: true` پس از آماده‌شدن مرجع، همان رکورد را به‌روزرسانی می‌کند.

رابطهٔ قلم با سفارش و فروشگاه بررسی می‌شود. مبلغ فروش واحدِ ارسالی در صورت وجود باید با snapshot همان قلم برابر باشد. بهای تأمین در صورت تغییر بعدی، snapshot جدید مستقلی لازم دارد و این قرارداد تاریخ اولیه را بازنویسی نمی‌کند.

## خطاها

| HTTP | کد | معنا |
| --- | --- | --- |
| 400 | `invalid_finance_operation` | schema، منبع، نسخه یا event type نامعتبر |
| 401 | `unauthorized` | نشست مالی معتبر نیست |
| 403 | `forbidden` | مجوز `finance.record` وجود ندارد |
| 409 | `operation_conflict` | شناسهٔ تکراری با payload متفاوت |

## نمونه و پذیرش

نمونهٔ ساختگی زیر یک رویداد پرداخت را ثبت می‌کند:

```json
{
  "schema_version": 1,
  "event_id": "evt-payment-1",
  "event_type": "payment.succeeded",
  "source": "cherriva",
  "source_version": 2,
  "order_id": "ORD-1043",
  "purchase_id": "BUY-501",
  "item_id": "i2",
  "store_id": "s2",
  "payment_attempt_id": "attempt-1",
  "payment_source": "gateway:test",
  "currency": "IRR",
  "amount": 8400000,
  "quantity": 2
}
```

آزمون‌های API و application در `finance_operations_test.go` و `finance_surface_test.go` مسیر پذیرفته، مرجع ناقص، retry، تعارض payload و رد نقش مشاهده‌گر را پوشش می‌دهند.

## محدودیت

این قرارداد persistence عملیاتی واقعی، اتصال provider، محاسبهٔ کمیسیون یا ثبت دفتر وجوه را انتخاب نمی‌کند. این موارد در Issueهای بعدی فاز مالی باقی می‌مانند.
