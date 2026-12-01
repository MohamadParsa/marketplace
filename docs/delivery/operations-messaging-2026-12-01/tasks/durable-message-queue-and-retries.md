---
id: FEAT-OPS-MESSAGING-001
title: صف پایدار پیام‌های غیر OTP، ورکر زمان‌بندی‌شده و سه retry پیام‌ها
status: in-review
owner: eliassarband
updated: 2026-12-01
related: [DEL-OPS-20261201]
approved_by: []
execution_authorized: true
implementation_status: done
---

# CV-OPS-01 — صف پایدار پیام‌های غیر OTP، ورکر زمان‌بندی‌شده و سه retry پیام‌ها

Issue: [#208](https://github.com/MohamadParsa/marketplace/issues/208)

## مسئله، دامنه و قواعد تأییدشده

پیام‌های غیر OTP از رخداد قطعی در همان تراکنش در outbox پایدار PostgreSQL ثبت شوند؛ worker با due_at و lease محدود بیرون تراکنش ارسال کند. restart، دو سطح سایت/پنل و callback تکراری پیام منطقی جدید نسازند. پنل وضعیت pending/retry/sent/failed/unknown و attemptها و زمان تلاش بعد را نشان دهد؛ دکمه قدیمی notification.retry که صرفاً success می‌ساخت حذف/جایگزین شود.

تصمیم مالک: یک تلاش اولیه + حداکثر۳retry برای خطای موقت. پیام معمولی در فاصله۱،۵،۱۵دقیقه؛ OTP همان کد و حداکثر در مهلت۹۰ثانیه فعلی، با بودجه زمانی محدود و بدون تماس شبکه زیر mutex عمومی. قبول provider با تحویل به گوشی یکی نیست. پاسخ نامشخص پس از ارسال بدون idempotency بیرونی به unknown/پیگیری برسد؛ تکرار کورکورانه یا موفقیت ساختگی ممنوع. نتیجه پیام، وضعیت مالی/سفارش را برنگرداند.

ارائه‌دهنده جاری SMS.ir طبق main پارساست؛ /v1/send/verify برای OTP و روش مصوب متن تراکنشی برای غیر OTP. کلید، متن خصوصی و OTP در لاگ یا گرید عمومی نباشند. ایمیل #82 نیازمند provider مستقل می‌ماند. #169 در بخش شبکه OTP و #168 در حفظ quota/cooldown مرجع‌اند؛ بستن خودکار تسک‌های امنیتی صرفاً با این تغییر مجاز نیست.

پذیرش: تست fake clock/worker، crash/restart/lease/replay، شکست موقت تا سقف، خطای دائمی بدون retry، unknown، حفظ جریان مالی، عدم قفل حساب مستقل هنگام کندی ارسال OTP، و کنترل مجوز پنل.

## وابستگی و شواهد پایان

مستقل؛ قواعد فعلی نقش/سفارش/حریم خصوصی محفوظ‌اند.

تست متناسب، مستندات، commit/push و ادغام main؛ کامنت نتیجه و شواهد در Issue و سپس بستن. پیاده‌سازی از فعال‌سازی واقعی و deploy جدا گزارش می‌شود.


[شاهد بررسی محلی](../issue-208-verification.md) · [راهنمای worker و تنظیم محیط](../message-worker-guide.md).

ادغام [PR #212](https://github.com/MohamadParsa/marketplace/pull/212) در main با کامیت47d60f1، هر۶بررسی CI موفق و Issue #208 با کامنت شواهد بسته شد.
