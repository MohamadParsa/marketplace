---
id: DEL-SREV-001
title: برنامه اصلاحات آزمون فروشندگان و کنترل قیمت و کوپن
status: in-review
owner: eliassarband
updated: 2026-11-30
related: [DOM-SELLER-OFFER-CONTROLS-001, ADR-010, PROD-ROLES-001]
approved_by: []
implementation_status: done
execution_authorized: true
---

# اصلاحات یکپارچهٔ آزمون فروشندگان — #187

والد پیگیری: [#187](https://github.com/MohamadParsa/marketplace/issues/187). مالک در ادامهٔ گفتگو اجرای هر ۹ تسک را به همین ترتیب، آزمون، مستندات، commit/push، ادغام در main و بستن با کامنت شاهد مجاز کرد. اجرای مجاز با پایان‌یافتن کار یکی نیست.

## پایان اجرای بسته

[گزارش پذیرش نهایی و تطبیق مالی](issue-196-verification.md) · [راهنمای فروشنده](../../user-guides/seller-guide.html) · [راهنمای کامل بک‌آفیس](../../user-guides/backoffice-guide.html). سه خرید تازه و چهار مرسوله تا تحویل، شش محصول/تنوع تازه و دو عرضه موجود هر فروشگاه بررسی شدند. اطلاعات حساب‌ها فقط در گزارش خصوصی محلی است. نتیجه CI و SHA ادغام هر تسک در کامنت Issue خودش ثبت می‌شود.

## تصمیم‌های صریح مالک

| موضوع | تصمیم |
| --- | --- |
| محصول جدید | فروشنده می‌سازد و ارسال می‌کند؛ پس از تأیید ادمین وارد کاتالوگ مشترک می‌شود. |
| تنوع جدید | فروشنده می‌سازد؛ تا تأیید ادمین عمومی/قابل عرضه نیست. |
| محیط محصولات فروشنده | دو تب «عرضه‌های من» و «کاتالوگ مجاز»؛ دستهٔ والد در فیلتر پنل زیرشاخه‌های مجاز را شامل می‌شود. این تصمیم، PLP مشتری را تغییر نمی‌دهد. |
| قیمت/تخفیف | [مرجع یکتای قواعد و معنای صفر](../../domains/pricing/seller-offer-controls.md). دو تنظیم جدا عمومی و قابل تغییر ادمین؛ مثال ۲٪ مقدار اولیهٔ قطعی نیست. |
| مرجع قیمت | عرضه‌های فعال و قابل خرید همان تنوع، حذف عرضه‌های خود فروشگاه، قیمت پایهٔ قبل از تخفیف. |
| اولین قیمت و صفر | تلورانس قیمت مثبت: اولین قیمت بدون مرجع نیازمند تأیید؛ صفر: حتی اولین قیمت تأیید قیمت نمی‌خواهد. تأیید محتوای محصول/تنوع همچنان مستقل لازم است. |
| تأیید دریافت | فروشنده هم با مجوز مستقلِ قابل اعطا/سلب ادمین و فقط در فروشگاه خودش، دلیل و تأیید صریح دریافت همه اقلام ثبت کند. کد مشتری/OTP تحویل آینده است. |
| کنسلی طلا | پیش‌فرض دسته با تغییر محصول/تنوع به اختیار ادمین؛ فقط انصراف اختیاری مشتری قبل از ارسال محدود شود. خرابی/مرجوعی، عدم تأمین و رسیدگی ادمین/پشتیبانی باقی بمانند. |
| کوپن | فقط ادمین؛ محدودیت روش فروش، روش پرداخت/درگاه، فروشگاه. در سبد مشترک فقط کالا/حمل فروشگاه مجاز مطابق نوع کوپن. |
| کوپن و کیف پول کامل | کوپن محدود به درگاه/روش پرداخت به استفادهٔ واقعی همان روش نیاز دارد؛ پرداخت تماماً کیف پول واجد شرایط نیست. |
| راهنما | پس از تعیین تکلیف اصلاحات، دو راهنمای نهایی فروشنده و ادمین؛ متنی/تصویری، از صفر تا صد، با نسخهٔ HTML قابل استفاده و PDF در صورت تولید و کنترل. |

[دلیل تغییر قواعد قبلی](../../decisions/adr-010-seller-review-and-approval-controls.md) · [خلاصهٔ پالایش‌شدهٔ آزمون](audit-findings.md) · [پرسش‌ها و پاسخ‌ها](../../product/open-questions.md#seller-review-20261129).

## صف منسجم

| کار | Issue | پوشش / وابستگی |
| --- | --- | --- |
| [CV-SREV-01 — محصول و تنوع پیشنهادی فروشنده، بررسی ادمین و دو تب کاتالوگ مجاز](tasks/seller-catalog-requests-and-workspace.md) | [#188](https://github.com/MohamadParsa/marketplace/issues/188) | F01، F02، F06، F07، F13 |
| [CV-SREV-02 — تلورانس عمومی قیمت و تخفیف فروشنده با گردش تأیید ادمین](tasks/seller-price-discount-tolerances.md) | [#189](https://github.com/MohamadParsa/marketplace/issues/189) | F03؛ پس از [#188](https://github.com/MohamadParsa/marketplace/issues/188) |
| [CV-SREV-03 — محدودیت کوپن ادمین بر روش فروش، روش پرداخت/درگاه و فروشگاه](tasks/admin-coupon-sales-payment-store-restrictions.md) | [#190](https://github.com/MohamadParsa/marketplace/issues/190) | خواستهٔ تازه؛ پس از [#189](https://github.com/MohamadParsa/marketplace/issues/189) |
| [CV-SREV-04 — مجوز قابل اعطا و سلب برای تأیید تحویل توسط فروشنده](tasks/scoped-seller-delivery-confirmation.md) | [#191](https://github.com/MohamadParsa/marketplace/issues/191) | F08 |
| [CV-SREV-05 — سیاست اختیاری کنسلی طلا با پیش‌فرض دسته و تغییر محصول/تنوع](tasks/admin-configurable-gold-cancellation-policy.md) | [#192](https://github.com/MohamadParsa/marketplace/issues/192) | F13 |
| [CV-SREV-06 — تکمیل شناسهٔ حمل و اصلاح نمایش نسخهٔ مؤثر در انتظار تأیید](tasks/shipping-identifiers-and-effective-review-state.md) | [#193](https://github.com/MohamadParsa/marketplace/issues/193) | F04، F05 |
| [CV-SREV-07 — یکدست‌سازی نمایش سفارش، هویت کاربر، تصاویر، ارقام و آدرس](tasks/seller-order-profile-and-display-polish.md) | [#194](https://github.com/MohamadParsa/marketplace/issues/194) | F09، F10، F11، F12 |
| [CV-SREV-08 — بازتولید و رفع ناهماهنگی گذرای سبد و خلاصهٔ checkout](tasks/cart-checkout-consistency-investigation.md) | [#195](https://github.com/MohamadParsa/marketplace/issues/195) | F14 |
| [CV-SREV-09 — پذیرش نهایی و راهنمای کامل تصویری فروشنده و ادمین](tasks/final-end-user-acceptance-and-illustrated-guides.md) | [#196](https://github.com/MohamadParsa/marketplace/issues/196) | خواستهٔ تازه؛ پس از [#188](https://github.com/MohamadParsa/marketplace/issues/188)، [#189](https://github.com/MohamadParsa/marketplace/issues/189)، [#190](https://github.com/MohamadParsa/marketplace/issues/190)، [#191](https://github.com/MohamadParsa/marketplace/issues/191)، [#192](https://github.com/MohamadParsa/marketplace/issues/192)، [#193](https://github.com/MohamadParsa/marketplace/issues/193)، [#194](https://github.com/MohamadParsa/marketplace/issues/194)، [#195](https://github.com/MohamadParsa/marketplace/issues/195) |

ترتیب پیشنهادی اجرا: #188 و #189، سپس #190؛ #191 تا #195 در حوزهٔ مستقل خود قابل پیگیری‌اند؛ #196 پس از تعیین تکلیف هر هشت کار قبلی و پذیرش نسخهٔ یکپارچه است. وابستگی محتوای تازه در #189 به #188 و اتصال نهایی کوپن به قیمت جدید در #190 به #189 است؛ بررسی/طراحی مستقل و اصلاح عرضه‌های موجود بی‌دلیل متوقف نشود. این ترتیب با دستور صریح مالک، ترتیب اجرای قطعی است؛ deploy تولید در دامنه نیست.

<a id="finding-coverage"></a>
## پوشش تمام یافته‌ها

| یافته | مالک اصلاح |
| --- | --- |
| F01 | [#188](https://github.com/MohamadParsa/marketplace/issues/188) |
| F02 | [#188](https://github.com/MohamadParsa/marketplace/issues/188) |
| F03 | [#189](https://github.com/MohamadParsa/marketplace/issues/189) |
| F04 | [#193](https://github.com/MohamadParsa/marketplace/issues/193) |
| F05 | [#193](https://github.com/MohamadParsa/marketplace/issues/193) |
| F06 | [#188](https://github.com/MohamadParsa/marketplace/issues/188) |
| F07 | [#188](https://github.com/MohamadParsa/marketplace/issues/188) |
| F08 | [#191](https://github.com/MohamadParsa/marketplace/issues/191) |
| F09 | [#194](https://github.com/MohamadParsa/marketplace/issues/194) |
| F10 | [#194](https://github.com/MohamadParsa/marketplace/issues/194) |
| F11 | [#194](https://github.com/MohamadParsa/marketplace/issues/194) |
| F12 | [#194](https://github.com/MohamadParsa/marketplace/issues/194) |
| F13 | [#188](https://github.com/MohamadParsa/marketplace/issues/188)، [#192](https://github.com/MohamadParsa/marketplace/issues/192) |
| F14 | [#195](https://github.com/MohamadParsa/marketplace/issues/195) |

در گزارش اولیه، F04 عدم ارائهٔ واقعی را اثبات نکرده بود و F14 گذرا بود. علت حذف عمومی در ساخت draft و race پاسخ دیررس بعداً بازتولید و اصلاح شدند؛ فساد ذخیره تصویر بازتولید نشد. [نتیجه و مرز شواهد](issue-196-verification.md).

<a id="ownership"></a>
## مالکیت یکتا و کارهای موجود

- #71 ماتریس و ممیزی جامع scope فروشنده را نگه می‌دارد؛ #188 و #191 اصلاح و تست محدود قابلیت خود را دارند. گزارش نهایی دوباره ممیزی موازی نمی‌سازد.
- #175 مالک نقص مشخص workspace است؛ دادهٔ عمومی مشترک با افشای دادهٔ خصوصی یکسان گزارش نشود.
- #72 مالک تحلیل عمومی مدل قیمت/طلا و خلأهای فرمول است؛ #189 مالک مشخص تنظیم تلورانس و تأیید قیمت/تخفیف روی عرضه‌های قیمت‌ثابت جاری است. نرخ/عیار/مالیات طلا در این بسته حدس زده نمی‌شود.
- #62 اولویت ویترین تخفیف است؛ موتور و مجوز تخفیف فروشنده در #189 با آن یکی نیست.
- #164 استرداد کل سفارش را نگه می‌دارد؛ #192 فقط اختیار/سیاست انصراف اختیاری را تکمیل می‌کند و مسیر مالی استرداد دیگری نمی‌سازد.
- تسک‌های درگاه #158..163 و امنیت #167..181 باز می‌مانند؛ این برنامه آن‌ها را انجام‌شده نمی‌خواند.

## شرط پایان و شواهد

برای هر child معیارهای قابل آزمون و برای #196 گزارش یکپارچه و راهنما لازم است. [BDD برنامه](../../bdd/features/experiences/seller-review-planning.feature) سناریوی طراحی است، runner اجرا نشده است. [آمادگی](../readiness.md) و موانع همان قابلیت پیش از اجرای آن بررسی شوند. اطلاعات حساب و تصاویر حاوی داده خصوصی آزمون در مخزن عمومی منتشر نمی‌شوند؛ حساب‌ها در راهنمای خصوصی محلی باقی‌اند.

## آمادگی پیش از انتخاب اجرا

| Issue | آمادگی قواعد / مانع بخش مربوط |
| --- | --- |
| #188 | قواعد محصول/تنوع و دو تب روشن؛ طراحی/تست همان مسیر پیش از اجرا تکمیل شود. |
| #189 | قواعد صفر، میانگین و سقف روشن؛ SREV-Q04 حل شد: صفر اولیه، ثبت مرجع هنگام درخواست و ارزیابی مجدد تأیید، بدون انتشار خودکار. |
| #190 | سه بُعد و تخصیص فروشگاه و منع کیف پول کامل روشن؛ SREV-Q03 حل شد: OR در گروه، AND بین گروه‌ها و سهم واقعی مثبتِ همین خرید از درگاه مجاز. |
| #191 | اختیار، scope، سلب مجوز و دلیل/تأیید روشن؛ کد مشتری آینده است. |
| #192 | سطح تنظیم و دامنهٔ انصراف روشن؛ SREV-Q05 حل شد: تنوع، محصول، نزدیک‌ترین دسته/والد؛ پیش‌فرض قدیمی آزاد و سفارش قدیمی ثابت. |
| #193/#194 | اصلاحات روشن؛ علت فنیِ مورد مشاهده‌شده پیش از رفع بررسی شود. |
| #195 | مرحلهٔ اول بازتولید و تشخیص است؛ نتیجه ناموفق به معنی رفع نیست. |
| #196 | هشت وابستگی تعیین تکلیف شدند؛ پذیرش و راهنما از نسخه یکپارچه نهایی ساخته شد. |

اجرای هر ۹ ردیف به دستور صریح مالک مجاز شد؛ SREV-Q03/Q04/Q05 نیز با پاسخ ۲۰۲۶-۱۱-۳۰ تعیین تکلیف شدند. وضعیت انجام هر قابلیت جداگانه با شواهد ثبت می‌شود.
