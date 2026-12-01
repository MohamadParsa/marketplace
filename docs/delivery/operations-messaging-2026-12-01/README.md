# صف پیام‌ها، اعلان تیم، کنترل فروش و نقشه — ۲۰۲۶-۱۲-۰۱

درخواست و پاسخ‌های مالک در همین گفتگو مجوز اجراست؛ وضعیت اسناد in-review و وضعیت پیاده‌سازی هر تسک جدا ثبت می‌شود.

| تسک | کار | وابستگی | PR ادغام‌شده |
| --- | --- | --- | --- |
| [#208](https://github.com/MohamadParsa/marketplace/issues/208) | [صف پایدار پیام‌های غیر OTP، ورکر زمان‌بندی‌شده و سه retry پیام‌ها](tasks/durable-message-queue-and-retries.md) | مستقل | [#212](https://github.com/MohamadParsa/marketplace/pull/212) |
| [#209](https://github.com/MohamadParsa/marketplace/issues/209) | [اعلان رویدادهای خرید و عملیات در گروه بله با تنظیمات ادمین](tasks/bale-team-event-notifications.md) | CV-OPS-01 | [#213](https://github.com/MohamadParsa/marketplace/pull/213) |
| [#210](https://github.com/MohamadParsa/marketplace/issues/210) | [توقف موقت خرید و شارژ کیف پول یا محدودکردن خرید به نقش‌های منتخب](tasks/temporary-checkout-restrictions.md) | مستقل | [#214](https://github.com/MohamadParsa/marketplace/pull/214) |
| [#211](https://github.com/MohamadParsa/marketplace/issues/211) | [تنظیمات نقشه نشان در پنل و راهنمای تهیه سرویس وب و تبدیل مختصات به نشانی](tasks/neshan-runtime-settings-and-activation-guide.md) | مستقل | [#215](https://github.com/MohamadParsa/marketplace/pull/215) |

## یافته‌های بررسی و تصمیم‌های مالک

- آخرین main پارسا در 9d87f6e، OTP را به SMS.ir منتقل کرده است؛ مبنای اجرا نسخه جدید است. ارسال فعلی تک‌تلاش و زیر قفل عمومی auth است؛ #169 هم‌پوشانی محدود دارد. اعلان غیر OTP فعلی صف واقعی ندارد و retry نمونه success ساختگی می‌سازد.
- تأیید مالک: یک تلاش اولیه و۳retry فقط خطاهای موقت؛ پیام معمولی در۱،۵،۱۵دقیقه؛ OTP همان کد در مهلت معتبر. شکست نهایی قابل پیگیری و بدون برگرداندن پرداخت/سفارش.
- بله: ثبت سفارش، پرداخت قطعی، عدم تأمین، ارسال/تحویل و درخواست لغو/مرجوعی؛ شماره سفارش/فروشگاه/مبلغ/لینک، بدون اطلاعات هویتی مشتری. تنظیم رویداد و فعال‌سازی فقط ادمین. API عادی بازو برای گروه؛ API کسب‌وکاری طبق مستند رسمی فقط چت شخصی است.
- فروش: سه حالت همه/هیچ‌کس/نقش‌های منتخب. ثبت و پرداخت سفارش پرداخت‌نشده و شارژ مستقل کیف پول محدود؛ عملیات سفارش پرداخت‌شده/رسیدگی مالی/callback قبلی ادامه دارد.
- نقشه: کد نشان از #101 موجود است. مالک تنظیمات پنل و راهنمای تهیه سرویس را انتخاب کرد؛ کلید و آزمون واقعی بعداً.

## منابع و مرزهای مشترک

[حوزه اعلان](../../domains/notifications/README.md) · [قرارداد SMS.ir](../../architecture/contracts/sms-ir-rest.md) · [نقشه آدرس](../../architecture/contracts/customer-address-map.md) · [نقش‌ها](../../product/roles.md) · [چرخه سفارش](../../architecture/contracts/order-lifecycle.md) · [لاگ](../../architecture/contracts/operation-logging.md).

منابع بیرونی در [API بله](https://docs.bale.ai/)، [OpenAPI رسمی SMS.ir](https://api.sms.ir/swagger/v1/swagger.json) و [راهنمای تهیه و تنظیم نشان](neshan-setup-guide.md) آمده‌اند.

## گزارش اجرا

[فهرست ماشین‌خوان](task-index.json) · [شاهد صف پیام‌ها](issue-208-verification.md) · [شاهد بله](issue-209-verification.md) · [شاهد کنترل فروش](issue-210-verification.md) · [شاهد تنظیمات نشان](issue-211-verification.md).

هر چهار تسک پس از موفقیت شش بررسی CI هر PR در `main` ادغام شدند و کامنت شواهد در ایشوها ثبت شد. هنگام ادغام سه PR اخیر، workflowهای انتشار API و بک‌آفیس موقتاً غیرفعال بودند و پس از ادغام دوباره فعال شدند. برای سه کامیت ادغام اخیر اجرای انتشار در GitHub ثبت نشد. حساب و کلید واقعی بله و نشان خارج از آزمون این بسته‌اند.
