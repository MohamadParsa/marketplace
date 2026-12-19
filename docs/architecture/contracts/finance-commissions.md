---
id: API-FIN-COMMISSIONS-001
title: قرارداد نرخ دسته و محاسبهٔ کمیسیون تجاری فروشندگان
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-08, API-FIN-OPERATIONS-001]
approved_by: []
---

# قرارداد نرخ دسته و محاسبهٔ کمیسیون تجاری فروشندگان

## هدف و مرز

این قرارداد نرخ تاریخ‌دار هر دسته و snapshot کمیسیون هر قلم سفارش را در projection مالی نگه می‌دارد. مبلغ پایه، مبلغ فروش همان قلم پس از تخفیف و پیش از markup روش فروش است. ثبت این projection پرداخت، تسویه، کسر از تسویه یا حرکت پول را انجام نمی‌دهد.

## عملیات و دسترسی

| روش و مسیر | کاربرد | دسترسی |
| --- | --- | --- |
| `GET /finance/commission-rates` | خواندن نرخ‌های دسته | `finance.read` |
| `POST /finance/commission-rates` | ثبت نرخ جدید با بازهٔ اعتبار و نسخهٔ بعدی | `finance.record` |
| `GET /finance/commissions` | خواندن نرخ‌ها، محاسبات و تعدیل‌ها | `finance.read` |
| `POST /finance/commissions/calculate` | محاسبه یا بازپردازش کنترل‌شدهٔ یک event | `finance.record` |
| `POST /finance/commissions/adjustments` | ثبت تعدیل ارجاع‌دار لغو یا مرجوعی | `finance.record` |

## مرجع schema

در این برش، JSON مسیرهای بالا مرجع اجرایی schema است. `event_id` در محاسبه کلید یکتا است و retry با payload یکسان همان snapshot را برمی‌گرداند.

| ورودی / خروجی | فیلد | نوع و قالب | الزامی / nullable | محدودیت / معنا |
| --- | --- | --- | --- | --- |
| rate | `category_id` | string | الزامی | دستهٔ دقیق، بدون fallback ارث‌بری |
| rate | `rate_bps` | integer | الزامی | از ۰ تا ۱۰۰۰۰، نرخ درصدی برحسب BPS |
| rate | `valid_from`, `valid_to` | ISO 8601 | اولی الزامی، دومی nullable | بازه‌های هم‌پوشان برای یک دسته پذیرفته نمی‌شوند |
| calculation | `event_id`, `order_id`, `item_id`, `source_version` | string/integer | الزامی | شناسهٔ event و رابطهٔ سفارش/قلم |
| calculation | `sale_unit_amount` | integer | nullable در ورودی | مبلغ واحد پس از تخفیف و پیش از markup، از snapshot خط سفارش تأیید می‌شود |
| calculation | `sale_amount` | integer | nullable در ورودی | مبلغ کل همان قلم در صورت ارسال، بدون ضرب دوباره در تعداد |
| calculation | `quantity` | integer | nullable در ورودی | تعداد فقط یک بار در `base_amount` اعمال می‌شود |
| calculation | `category_id`, `rate_id`, `rate_version`, `rate_bps` | string/integer | خروجی snapshot | دسته و نرخ انتخاب‌شده در زمان event |
| calculation | `base_amount`, `commission_amount` | integer | خروجی | مبلغ پایه و حاصل نرخ، بدون ضرب دوباره |
| calculation | `purchase_cost_unit_amount` | nullable integer | اختیاری | فقط snapshot بهای تأمین، بدون اثر در کمیسیون |
| adjustment | `calculation_id`, `kind`, `amount`, `quantity` | string/integer | الزامی | `kind` فقط `cancellation` یا `return`، تعدیل رکورد جداست |

## قواعد ارتباط

- خط quote در صورت وجود مرجع سفارش منبع مبلغ پیش از markup است. `CashUnitPrice` بر `UnitPrice` نهایی مقدم است.
- نرخ فقط با `category_id` دقیق و بازهٔ اعتبار event انتخاب می‌شود. تغییر نرخ یا قیمت پیشنهاد، calculation تاریخی را تغییر نمی‌دهد.
- مبلغ پایه برابر مبلغ واحد ضربدر تعداد است و کمیسیون بر همان مبلغ محاسبه می‌شود. مقدار کل دوباره در تعداد ضرب نمی‌شود.
- نبود نرخ، quote، دسته، currency یا snapshot معتبر، رکورد `exception` با `exception_code` می‌سازد و مبلغ صفر را به‌عنوان نتیجهٔ معتبر پنهان نمی‌کند.
- retry با event یکسان و payload متفاوت تعارض دارد. retry کنترل‌شده با `replay: true` فقط exception قبلی را پس از رفع مرجع بازپردازش می‌کند.
- تعدیل لغو و مرجوعی به calculation ارجاع می‌دهد و آن را mutate نمی‌کند. اثر حسابداری تعدیل در این قرارداد تعیین نشده است.

## خطاها

| شناسه خطا | شرط وقوع | پاسخ / وضعیت | رفتار مصرف‌کننده |
| --- | --- | --- | --- |
| `invalid_request` | schema، نرخ، شناسه یا مقدار نامعتبر | ۴۰۰ | ورودی را اصلاح کند |
| `forbidden` | نبود `finance.record` یا `finance.read` | ۴۰۳ | نشست یا مجوز را بررسی کند |
| `state_conflict` | بازهٔ نرخ هم‌پوشان، idempotency متفاوت یا event متعارض | ۴۰۹ | تعارض را رفع کند و با شناسهٔ تازه retry کند |
| `not_found` | calculation مرجع تعدیل پیدا نشود | ۴۰۴ | شناسهٔ snapshot را بررسی کند |

## نمونه و پذیرش

دو واحد با `sale_unit_amount=1000000` و `rate_bps=300`، `base_amount=2000000` و `commission_amount=60000` می‌سازند. اگر quote مبلغ نهایی ۱۱۰۰۰۰۰ را به‌دلیل markup نگه داشته باشد، snapshot مبلغ پایه همچنان ۱۰۰۰۰۰۰ است. تغییر نرخ آینده و تغییر قیمت پیشنهاد نتیجهٔ این event را تغییر نمی‌دهد. retry همان event رکورد دوم نمی‌سازد. نبود نرخ رکورد exception می‌سازد و تعدیل مرجوعی در مجموعهٔ جدا ثبت می‌شود.

## پرسش‌ها و تصمیم‌ها

سیاست ارث‌بری نرخ از دستهٔ والد، زمان استحقاق کمیسیون، اثر مرجوعی/لغو بر مبلغ، و نحوهٔ وصول مستقل یا کسر از تسویه هنوز به تأیید مالک نیاز دارند. این قرارداد و کد با وضعیت `in-review` ارائه شده‌اند و این موارد را انتخاب نمی‌کنند.
