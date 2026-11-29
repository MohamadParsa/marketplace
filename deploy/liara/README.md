# وضعیت بسته استقرار

برای به‌روزرسانی [فروشگاه فعلی چریوا](https://www.cherriva.ir/) در حالت فقط کاتالوگ، از ریشه مخزن اجرا کنید:

```sh
bash deploy/liara/release.sh
```

این فرمان آخرین `main` گیت‌هاب را در یک پوشهٔ کاری موقت می‌سازد و پس از انتشار، فایل رابط جدید و مسیر سلامت دامنه را بررسی می‌کند. تا وقتی اصلاح کاتالوگ وارد `main` نشده، به کامیت محلی `0d28fe0` در همین checkout نیاز دارد. اجرای فرمان به Git، Go، Node.js و نشست فعال Liara CLI نیاز دارد؛ در صورت نیاز با `npx --yes --package @liara/cli@9.7.0 liara login` وارد شوید.

آرگومان `all` فروشگاه و [بک‌آفیس آزمایشی](https://backoffice.cherriva.ir/) را پشت سر هم منتشر می‌کند. آرگومان `backoffice` فقط بک‌آفیس را منتشر می‌کند؛ افزودن `--build-only` بعد از نام مقصد فقط بیلد و تست محلی را اجرا می‌کند. مسیر انتشار فعلی migration اجرا نمی‌کند و سرویس، پلن یا دیسک جدید نمی‌سازد.

Dockerfile جاری هر دو سطح را build می‌کند و به‌صورت پیش‌فرض حالت production پایدار می‌خواهد. [راهنمای جاری استقرار و گیت انتشار #30](../../docs/delivery/initial-launch/production-handoff.md) را برای تنظیم DATABASE_URL، مهاجرت و SMS بخوانید. استقرار این تغییر توسط agent انجام نشده است.

## دریافت سورس و کنترل build برای انتشار

نسخه یکپارچه در [PR #106](https://github.com/MohamadParsa/marketplace/pull/106) برای ادغام در `main` تجمیع شده است؛ پس از ادغام، مبنای انتشار `origin/main` است. در checkout بدون تغییر محلی، سورس انتشار را دریافت کنید:

```powershell
git fetch origin
git switch main
git pull --ff-only origin main
```

context ساخت image باید **ریشه مخزن** باشد؛ `apps/api` یا `apps/backoffice-web` به‌تنهایی بسته‌های مشترک رابط‌ها را ندارند. Dockerfile بسته‌های `commerce-client`، `date-controls` و `identity-client` را کنار سورس دو رابط کپی می‌کند. فرمان کنترل build از ریشه:

```sh
docker build --file deploy/liara/Dockerfile --tag cherriva:local .
```

job مستقل `container-build` در [CI](../../.github/workflows/ci.yml) همین image را می‌سازد؛ نتیجه آن صرفاً تأیید build است و migration، تنظیم محیط، دامنه یا انتشار واقعی را تأیید نمی‌کند. workflowهای قدیمی `deploy-api` و `deploy-backoffice` با context مستقل app، جای این مسیر image مشترک نیستند. متغیرهای `LIARA_API_APP`/`LIARA_BACKOFFICE_APP` و secret انتشار در بررسی ۲۰۲۶-۱۱-۲۹ در GitHub تنظیم نبودند؛ ادغام `main` به‌تنهایی استقرار Liara را انجام نمی‌دهد.

مطالب پایین **سابقه استقرار نسخه بررسی** هستند؛ ادعاهای حافظه‌ای/APP_ENV=test آن‌ها دستور انتشار عملیاتی جاری نیستند.

# استقرار نسخه بررسی بک‌آفیس

این بسته فقط برای داده ساختگی است؛ ورود آزمون، notifier حافظه و آداپتر مالی آزمون دارد. پس از restart داده‌ها از fixture بازسازی می‌شوند و اتصال واقعی پرداخت/پیامک/حمل وجود ندارد. این نسخه مجوز استفاده عملیاتی با داده واقعی ندارد.

یک برنامه Docker در Liara، API و خروجی مستقل build بک‌آفیس را از یک origin ارائه می‌کند. این بسته‌بندی برای بررسی صفحات است و مرز کد frontend و backend را ادغام نمی‌کند.

از ریشه مخزن:

```sh
npx @liara/cli@9 login
npx @liara/cli@9 network:create --name marketplace-review
npx @liara/cli@9 create --app marketplace-bo-review --platform docker --plan small-g2 --feature-plan basic --network marketplace-review
npx @liara/cli@9 deploy --app marketplace-bo-review --path . --platform docker --dockerfile deploy/liara/Dockerfile --liara-json deploy/liara/liara.json --port 8080 --no-app-logs
```

برنامه و شبکه بالا در ۲۰۲۶-۱۱-۱۴ ایجاد شدند؛ برای استقرار بعدی فقط فرمان deploy اجرا شود. رمز/توکن در repository یا دستور ثبت‌شده قرار نمی‌گیرد.

## نتیجه استقرار

[نسخه عمومی بک‌آفیس](https://marketplace-bo-review.liara.run) با release `aaknbxkd912k` منتشر شده است. build کانتینر، health check و smoke test مرورگر روی ۱۵ نما موفق بودند. گزارش کامل در [پیشرفت مرحله ۱](../../docs/delivery/stage-1-progress.md) آمده است.

ورود مدیر آزمون با `09000000001` انجام می‌شود؛ کد آزمون در خود فرم نمایش داده می‌شود. برای بررسی نقش‌های دیگر از دکمه حساب‌های آزمون استفاده کنید.

طبق اعلام Liara، زیردامنه پیش‌فرض تا یک هفته بعد از اولین deploy معتبر است. برای دسترسی پایدار باید دامنه اختصاصی به برنامه اضافه شود؛ هنوز چنین دامنه‌ای تنظیم نشده است.
