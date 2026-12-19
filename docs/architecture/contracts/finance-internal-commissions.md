---
id: API-FIN-INTERNAL-COMMISSIONS-001
title: قرارداد انتساب و محاسبهٔ پورسانت نیروهای چریوا
status: in-review
owner: product-owner
updated: 2026-12-18
related: [CV-FIN-09, API-FIN-COMMISSIONS-001]
approved_by: []
---

# قرارداد انتساب و محاسبهٔ پورسانت نیروهای چریوا

## هدف و مرز

این قرارداد انتساب تاریخ‌دار شخص به نقش، فروشگاه و دسته و نرخ مختص همان ترکیب را نگه می‌دارد. محاسبه به snapshot کمیسیون تجاری قلم در [API-FIN-COMMISSIONS-001](finance-commissions.md) ارجاع می‌دهد. پورسانت داخلی از کمیسیون دریافتی فروشنده و کارمزد درگاه جداست و این قرارداد بدهی قطعی یا پرداخت را ثبت نمی‌کند.

## نقش‌ها و عملیات

نقش‌های دادهٔ آزمون `operator` برای نیروی عملیات فروشگاه، `representative` برای نماینده و `supervisor` برای ناظر هستند. مدیر مجاز می‌تواند نرخ و انتساب هر ترکیب را با بازهٔ اعتبار مستقل ثبت کند.

| روش و مسیر | کاربرد | دسترسی |
| --- | --- | --- |
| `GET /finance/internal-commission-rates` | خواندن نرخ‌های پورسانت | `finance.read` |
| `POST /finance/internal-commission-rates` | ثبت نرخ تاریخ‌دار فروشگاه/دسته/نقش | `finance.record` |
| `POST /finance/internal-commission-assignments` | ثبت انتساب تاریخ‌دار شخص | `finance.record` |
| `GET /finance/internal-commissions` | خواندن انتساب، نرخ، محاسبه و تعدیل | `finance.read` |
| `POST /finance/internal-commissions/calculate` | ساخت snapshot محاسبه | `finance.record` |
| `POST /finance/internal-commissions/adjustments` | ثبت تعدیل لغو یا مرجوعی | `finance.record` |

## مرجع schema

در این برش، JSON مسیرهای بالا مرجع اجرایی schema است. `event_id` در محاسبه یکتا است و retry با payload یکسان رکورد دوم نمی‌سازد.

| موجودیت | فیلد | نوع و قالب | الزامی / nullable | محدودیت / معنا |
| --- | --- | --- | --- | --- |
| rate | `store_id`, `category_id`, `role` | string | الزامی | کلید دقیق نرخ، بدون fallback دسته یا فروشگاه |
| rate | `rate_bps` | integer | الزامی | از ۰ تا ۱۰۰۰۰ |
| rate/assignment | `valid_from`, `valid_to` | ISO 8601 | اولی الزامی، دومی nullable | بازه‌های هم‌پوشان برای همان کلید پذیرفته نمی‌شود |
| assignment | `person_id` | string | الزامی | شخص صاحب snapshot نقش |
| calculation | `commission_calculation_id` | string | ترجیحی | ارجاع به مبنا و تعداد کمیسیون تجاری همان قلم |
| calculation | `person_id`, `role`, `assignment_id`, `assignment_version` | string/integer | خروجی snapshot | انتساب مؤثر در زمان event |
| calculation | `rate_id`, `rate_version`, `rate_bps` | string/integer | خروجی snapshot | نرخ مؤثر در زمان event |
| calculation | `base_amount`, `sale_unit_amount`, `quantity`, `commission_amount` | integer | خروجی | تعداد فقط یک بار در مبنا اعمال می‌شود |
| calculation | `debt_status` | string | خروجی | فعلاً `pending_policy` و بدون ثبت بدهی قطعی |
| adjustment | `calculation_id`, `kind`, `amount`, `quantity` | string/integer | الزامی | `kind` فقط `cancellation` یا `return` |

## قواعد ارتباط

- محاسبه از `finance.CommissionCalculation` پذیرفته‌شده snapshot مبلغ پایه را می‌گیرد و شناسه‌های رابطه را با آن تطبیق می‌دهد.
- نرخ و انتساب فقط با فروشگاه، دسته، نقش و زمان دقیق event انتخاب می‌شوند. تغییر آیندهٔ نرخ یا انتساب، calculation تاریخی را تغییر نمی‌دهد.
- چند انتساب هم‌زمان برای یک نقش، بدون تصمیم مالک دربارهٔ ترکیب نماینده/ناظر، رکورد `exception` با `multiple_assignments_policy_pending` می‌سازد.
- نبود مبنای کمیسیون، نرخ یا انتساب، رکورد exception می‌سازد. محاسبهٔ `calculated` بدهی قطعی یا posting دفتر وجوه نیست و `debt_status=pending_policy` دارد.
- لغو و مرجوعی با adjustment جدا ثبت می‌شوند و calculation اصلی mutate نمی‌شود.
- retry با event یکسان و payload متفاوت تعارض دارد. retry با `replay: true` فقط exception قبلی را پس از رفع مرجع بازپردازش می‌کند.

## خطاها

| شناسه خطا | شرط وقوع | پاسخ / وضعیت | رفتار مصرف‌کننده |
| --- | --- | --- | --- |
| `invalid_request` | role، بازه، نرخ یا شناسه نامعتبر | ۴۰۰ | ورودی را اصلاح کند |
| `forbidden` | نبود مجوز مالی | ۴۰۳ | نشست یا مجوز را بررسی کند |
| `state_conflict` | بازهٔ هم‌پوشان، idempotency متفاوت یا event متعارض | ۴۰۹ | تعارض را رفع کند |
| `not_found` | calculation مرجع تعدیل پیدا نشود | ۴۰۴ | شناسهٔ snapshot را بررسی کند |

## نمونه و پذیرش

یک قلم با مبنای ۲٬۰۰۰٬۰۰۰، انتساب `person-1` در نقش `operator` و نرخ ۵٪، snapshot پورسانت ۱۰۰٬۰۰۰ می‌سازد و شناسه و نسخهٔ انتساب و نرخ را نگه می‌دارد. تغییر آیندهٔ هر دو نتیجهٔ قبلی را تغییر نمی‌دهد. دو انتساب هم‌زمان برای یک نقش exception سیاستی می‌سازد. retry همان event رکورد تکراری ندارد و تعدیل مرجوعی در مجموعهٔ جدا ثبت می‌شود.

## پرسش‌ها و تصمیم‌ها

مبنای پولی، اجازهٔ جمع‌کردن نماینده و ناظر روی یک قلم، تقدم یا سقف نرخ و شرط زمان استحقاق هنوز تصمیم مالک می‌خواهند. این قرارداد بدهی قطعی، تسویه یا پرداخت پورسانت را انتخاب نمی‌کند و وضعیت آن `in-review` است.
