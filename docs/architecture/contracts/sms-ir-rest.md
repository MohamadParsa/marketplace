---
id: API-NOTIFICATIONS-SMS-001
title: مرجع اتصال پیامکی SMS.ir REST
status: in-review
owner: unassigned
updated: 2026-11-30
related: [DOM-IDENTITY-001, DOM-NOTIFICATIONS-001, API-IAM-SMS-001, API-OPERATION-LOGGING-001]
approved_by: []
---

# مرجع اتصال پیامکی SMS.ir REST

## هدف و طرف‌ها

طبق درخواست مالک در ۲۰۲۶-۱۱-۳۰، SMS.ir ارائه‌دهنده [رمز یک‌بارمصرف (OTP)](../../domains/identity/README.md) در API سمت سرور چریوا است. این سند APIهای مرتبط با [اعلان‌های تراکنشی](../../domains/notifications/README.md) را هم مستند می‌کند. سابقه ارائه‌دهنده قبلی در [قرارداد کاوه‌نگار](kavenegar-rest-otp.md) و تصمیم‌های باقی‌مانده در [Q-025](../../product/open-questions.md#q-025) آمده‌اند.

در ۲۰۲۶-۱۱-۳۰، راهنمای پنل صفحه ورود را نمایش داد. جزئیات API از OpenAPI عمومی و SDK رسمی بررسی شدند. بررسی تنظیمات حساب، جدول کامل کدهای پاسخ و شرایط عملیاتی پنل به دسترسی حساب نیاز دارد. [مقدمه پنل](https://app.sms.ir/developer/help/introduction) · [Swagger](https://api.sms.ir/swagger/index.html) · [OpenAPI v1](https://api.sms.ir/swagger/v1/swagger.json) · [SDK رسمی TypeScript](https://github.com/IPeCompany/SmsPanelV2.TypeScript)

## عملیات و دسترسی

مبدأ API برابر `https://api.sms.ir` و نسخه مسیرها `v1` است. عملیات زیر با HTTPS و هدر `x-api-key` فراخوانی می‌شوند. بدنه درخواست ارسال JSON است. [OpenAPI v1](https://api.sms.ir/swagger/v1/swagger.json)

| عملیات | کاربرد |
| --- | --- |
| `POST /v1/send/verify` | ارسال به یک موبایل با الگوی از پیش تعریف‌شده در پنل و مقداردهی پارامترهای آن. این مسیر برای OTP بررسی شده است. |
| `POST /v1/send/bulk` و `POST /v1/send/likeTolike` | به‌ترتیب متن مشترک برای چند گیرنده و متن جدا برای هر گیرنده، با `lineNumber`. انتخاب روش و خط ارسال اعلان‌های تراکنشی در Q-025 پیگیری می‌شود. |
| `GET /v1/send/{messageId}` و `GET /v1/send/pack/{packId}` | استعلام یک پیام یا بسته پیام‌های ارسال‌شده. |
| `GET /v1/templates/{id}`، `GET /v1/line` و `GET /v1/credit` | مشاهده الگو و وضعیت بررسی آن، خط‌های حساب و اعتبار حساب. |

راهنماهای پنل شامل [ارسال با الگو](https://app.sms.ir/developer/help/verify)، [گزارش ارسال](https://app.sms.ir/developer/help/sendReports) و [کدهای وضعیت](https://app.sms.ir/developer/help/statusCode) هستند.

## مرجع ساختار درخواست و پاسخ

| عملیات | فیلدها | نحوه استفاده در بازارگاه |
| --- | --- | --- |
| درخواست ارسال الگو | `mobile` رشته، `templateId` عدد صحیح و `parameters` آرایه زوج‌های رشته‌ای `name` و `value` | مقصد از هویت یا رخداد مجاز می‌آید. نام پارامترها با الگوی حساب تطبیق داده می‌شود. قالب شماره پذیرفته‌شده پیش از اتصال بررسی شود. |
| پاسخ ارسال الگو | `status` عدد صحیح، `message` و `data.messageId` و `data.cost` در پاسخ موفق | آداپتر OTP با HTTP `200`، `status: 1` و شناسه پیام مثبت، درخواست را پذیرفته تلقی می‌کند. شناسه پیام مرجع استعلام است. |
| گزارش پیام | `data.deliveryState` و `data.deliveryDateTime`، هر دو قابل‌تهی | نمونه رسمی `0` را در حال بررسی و `1` را رسیده به گوشی تعریف می‌کند. مقدار خالی یعنی نتیجه تحویل در پاسخ گزارش نشده است. پاسخ ممکن است `mobile` و `messageText` را هم برگرداند. |

پذیرش ارسال و دریافت `messageId` امکان پیگیری را فراهم می‌کند. تحویل به گوشی از گزارش پیام و وضعیت آن تعیین می‌شود. [OpenAPI v1](https://api.sms.ir/swagger/v1/swagger.json) · [نمونه پاسخ SDK رسمی](https://github.com/IPeCompany/SmsPanelV2.TypeScript/blob/main/tests/setup/testUtils.ts) · [نمونه رسمی وضعیت‌های تحویل](https://github.com/IPeCompany/SmsPanelV2.DotNetCore.Samples/blob/main/IPE.SmsIrSamples.DotNetCore/Report/Models/DeliveryState.cs)

## خطاها

ستون رفتار، پیشنهاد پیگیری برای اتصال تراکنشی است. اصلاح #208: آداپتر OTP یک تلاش اولیه و حداکثر۳retry فقط برای رد موقت قطعی۴۲۹با همان کد انجام می‌دهد؛ در بودجه۲۰ثانیه، با رعایت Retry-After و بدون نگه‌داشتن mutex عمومی. سایر نتیجه‌های نامشخص کورکورانه تکرار نمی‌شوند. آداپتر و در خطای ارتباط یا رد پاسخ، خطای عمومی `otp_provider_unavailable` برمی‌گرداند. معنای کدهای HTTP از SDK رسمی آمده است. [مدیریت خطا در SDK رسمی .NET](https://github.com/IPeCompany/SmsPanelV2.DotNet/blob/main/IPE.SmsIrClient/Extensions/HttpRequestExtensions.cs)

| نتیجه | معنا | رفتار پیشنهادی |
| --- | --- | --- |
| HTTP `400` | خطای درخواست یا منطق API | خطای پالایش‌شده ثبت شود و درخواست تا اصلاح علت تکرار نشود. |
| HTTP `401` / `403` | احراز هویت ناموفق یا رد دسترسی | پیکربندی یا دسترسی حساب بررسی شود و تلاش خودکار متوقف شود. |
| HTTP `429` | محدودیت نرخ | تلاش مجدد با فاصله و در محدوده سیاست همان جریان، در صورت مشخص‌بودن نتیجه ارسال. |
| HTTP `500`، timeout پس از ارسال یا پاسخ ناقص | خطای سرویس یا نتیجه نامشخص | نتیجه نامشخص ثبت شود. استعلام با شناسه موجود یا بررسی عملیاتی، پیش از تصمیم ارسال مجدد انجام شود. |

## قواعد ارتباط

کلید SMS.ir در تنظیمات امن هر محیط نگهداری می‌شود. آداپتر OTP فقط نشانی HTTPS تعیین‌شده را فراخوانی می‌کند. لاگ نام ارائه‌دهنده، شناسه همبستگی عملیات، زمان و وضعیت پالایش‌شده را ثبت می‌کند. هدر کلید، شماره کامل، کد OTP و متن پیام از لاگ و خروجی عمومی حذف می‌شوند. [قرارداد لاگ عملیات](operation-logging.md)

کلید یکتایی اعلان و سقف تلاش مجدد از قواعد اطلاع‌رسانی پیروی می‌کنند. OpenAPI برای ارسال الگو کلید idempotency نشان نمی‌دهد. در صورت قطع ارتباط پس از درخواست ارسال، تکرار خودکار می‌تواند پیام دوم تولید کند. شکست اعلان نباید وضعیت خرید، تأمین یا ارسال سفارش را تغییر دهد. [حوزه اطلاع‌رسانی](../../domains/notifications/README.md)

## سازگاری

آداپتر SMS.ir پشت `auth.OTPNotifier` استفاده می‌شود. تولید و اعتبارسنجی کد، مهلت، سقف تلاش و ارسال مجدد طبق قرارداد هویت انجام می‌شوند. برای اجرای عمومی، `SMS_IR_API_KEY` و `SMS_IR_TEMPLATE_ID` لازم‌اند. `SMS_IR_OTP_PARAMETER` به‌طور پیش‌فرض `CODE` است و باید با نام پارامتر الگوی تأییدشده تطبیق داشته باشد. در `local/test`، اگر تنظیمات لازم کامل نباشند، فرستنده آزمون استفاده می‌شود. [آداپتر OTP](../../../apps/api/internal/adapters/smsir/notifier.go) · [قواعد هویت](../../domains/identity/README.md) · [راهنمای استقرار](../../../deploy/liara/README.md)

## نمونه و پذیرش

نمونه مستنداتی با مقادیر ساختگی. نام `CODE` و شناسه الگو برای نمایش شکل درخواست‌اند.

```http
POST /v1/send/verify HTTP/1.1
Host: api.sms.ir
Content-Type: application/json
x-api-key: <SMS_IR_API_KEY>

{
  "mobile": "09000000001",
  "templateId": 10000,
  "parameters": [
    {"name": "CODE", "value": "123456"}
  ]
}
```

آزمون‌های آداپتر با پاسخ ساختگی، درخواست، پذیرش، رد پاسخ، قطع ارتباط، جلوگیری از ارسال دوباره و پالایش داده حساس را پوشش می‌دهند. آزمون تحویل با کلید و الگوی حساب واقعی در Q-025 باز است. [آزمون‌های آداپتر](../../../apps/api/internal/adapters/smsir/notifier_test.go)

## پرسش‌ها و تصمیم‌ها

تنظیم و آزمون حساب OTP و تصمیم‌های ارسال و تحویل اعلان تراکنشی در [Q-025](../../product/open-questions.md#q-025) ثبت شده‌اند.


## ارسال صف غیر OTP — #208

worker از POST /v1/send/bulk با lineNumber، messageText و mobiles و همان هدر x-api-key استفاده می‌کند. خط خدماتی مجاز برای اعلان تراکنشی در SMS_IR_TRANSACTIONAL_LINE تنظیم شود؛ بدون کلید/خط، پیام در انتظار پیکربندی و بدون ارسال واقعی می‌ماند. پذیرش فقط با status=1 و messageIds مثبت ثبت می‌شود. credential هرگز در context ساخت یا VITE قرار نمی‌گیرد. خط واقعی/اعتبار/تحویل گوشی باید جداگانه با مالک حساب بررسی شود.
