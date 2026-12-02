# انتشار کامل چریوا روی لیارا

مسیر جاری انتشار، image مشترک [Dockerfile](Dockerfile) از **ریشه مخزن** و آخرین `origin/main` است. [تحویل عملیاتی](../../docs/delivery/initial-launch/production-handoff.md) مرجع آماده‌سازی داده است. انتشار واقعی در بررسی۲۰۲۶-۱۱-۲۹ انجام نشده؛ نشست Liara این دستگاه فعال نبود.

## علت اختلاف سایت و لوکال

اسکریپت قبلی در `6950154`، storefront را با `VITE_CATALOG_ONLY=true` و `catalog-preview` منتشر می‌کرد و به overlay محلی `0d28fe0` وابسته بود که در `main` نیست. برای بک‌آفیس هم `APP_ENV=test` در image می‌گذاشت. بنابراین انتشار آخرین main با آن فرمان، نسخه کامل محصول را منتشر نمی‌کرد؛ سلامت صفحه اصلی و health برای کشف اختلاف کافی نبود.

اسکریپت جدید overlay ندارد؛ snapshot پاک گیت را با `git archive` می‌گیرد، دو رابط و `cmd/api` واقعی را می‌سازد و production را پیش‌فرض می‌کند. `/release.json` شامل کامیت، سطح و `mode=full` است. تنظیمات runtime لیارا بر image مقدم‌اند؛ preflight پیش از انتشار test/review و سطح اشتباه را رد می‌کند. این کنترل حضور/قالب است؛ اتصال DB، تحویل SMS یا کفایت داده کسب‌وکار را تأیید نمی‌کند.

## مقصد و پیش‌نیازها

| سطح | برنامه موجود | دامنه | تنظیم سطح و ریشه |
| --- | --- | --- | --- |
| سایت | `cherriva-store-review` | `https://www.cherriva.ir` | `WEB_SURFACE=storefront`، `WEB_ROOT=/app/storefront` |
| بک‌آفیس و پنل فروشنده | `marketplace-bo-review` | `https://backoffice.cherriva.ir` | `WEB_SURFACE=backoffice`، `WEB_ROOT=/app/backoffice` |

نام تاریخی review در شناسه برنامه مجوز test روی دامنه فروش نیست. مقصدها از اسکریپت قبلی گرفته شده‌اند؛ تنظیمات فعلی secret، دیسک، replica و منشأ DB به دسترسی Console نیاز دارند و تأیید نشده‌اند.

ابزارهای لازم: Bash (Linux/macOS یا Git Bash ویندوز)، Git، Node.js22+، npm و نشست معتبر لیارا. `--build-only` به Docker فعال هم نیاز دارد. CLI روی `9.7.0` ثابت است. [مستندات رسمی deploy](https://docs.liara.ir/references/cli/deploy-app/) مرجع `--path`، `--dockerfile` و `--build-arg` است.

تنظیمات خصوصی هر دو برنامه را در Console کنترل کنید؛ مقادیر محرمانه را در Git/Issue/پیام عمومی نگذارید:

| تنظیم | مقدار موردنیاز |
| --- | --- |
| `APP_ENV` | `production`؛ override قدیمی test/local حذف شود |
| `DATABASE_URL` | یک PostgreSQL پایدار live مشترک دو سطح؛ DB بررسی را به live تغییر نام ندهید |
| `REVIEW_DATABASE_URL` | حذف شود |
| `SMS_IR_API_KEY` و `SMS_IR_TEMPLATE_ID` | کلید SMS.ir و شناسه عددی مثبت الگوی تأییدشده OTP در هر دو سطح، پیش از انتشار نسخه جدید |
| `SMS_IR_OTP_PARAMETER` | اختیاری با پیش‌فرض `CODE`. در صورت تفاوت، نام دقیق پارامتر در الگوی SMS.ir را وارد کنید |
| `WEB_SURFACE` و `WEB_ROOT` | مطابق جدول؛ یا حذف override قدیمی و استفاده از پیش‌فرض image همان سطح |
| `PORT` و `BIND_HOST` | پورت۸۰۸۰؛ bind خالی یا `0.0.0.0` |
| `PAYMENT_GATEWAY_ENCRYPTION_KEY` | کلید پایدار base64 از۳۲بایت تصادفی، برای credentialهای درگاه؛ در دو سطح یکسان و همراه backup محفوظ باشد؛ با هر deploy عوض نشود |
| `PAYMENT_PUBLIC_BASE_URL` | `https://www.cherriva.ir` در هر دو سطح؛ مسیر callback متعلق به کد است؛ اتصال درگاه معوق است |
| `OPERATION_LOG_DIR` | پیش‌فرض image: `/var/lib/cherriva/operation-logs`، خصوصی و قابل نوشتن؛ دیسک خصوصی `operation-logs` در **هر دو app** پیش از انتشار ساخته شود |
| منابع و replica | حافظهٔ نسخهٔ کامل در staging اندازه‌گیری شود. نشست‌ها در PostgreSQL مشترک پایدارند و کش محلی هر نمونه ظرفیت جداگانه دارد |

دیسک لاگ برای هر سطح جدا و با دسترسی کاربر `app` باشد؛ mount ممکن است مالکیت پوشه image را بپوشاند. مسیر بیرون web-root باشد. سیاست۷روز فنی،۳۰روز رفتاری و سقف۵۰۰MB در [راهنمای لاگ](../../docs/delivery/logging-gateway-plan-2026-11-28/local-logging-guide.md) است. اتصال‌ها در [storefront.json](storefront.json) و [backoffice.json](backoffice.json) صریح‌اند؛ اتصال قبلی `catalog-import-cache:/catalog-cache` بک‌آفیس حفظ شده است. اگر Console دیسک دیگری دارد، پیش از انتشار mapping آن در فایل سطح مربوط بررسی/اضافه شود. اسکریپت دیسک ایجاد نمی‌کند؛ دیسک لاگ هر app یک‌بار با فضای کافی برای سقف۵۰۰MB و حاشیه rotation ساخته شود. داده سفارش/تصویر/رسید در PostgreSQL است؛ cache جای backup DB نیست.

طبق [مستندات Docker لیارا](https://docs.liara.ir/paas/docker/how-tos/use-disk/)، فایل‌سیستم Docker معمولاً قابل نوشتن اما موقت است؛ بدون mount، لاگ پس از restart پایدار نیست. پس از اولین انتشار، قابل‌نوشتن‌بودن مسیر با کاربر سرویس و حفظ لاگ پس از restart را در staging کنترل کنید. ساخت/مالکیت دیسک‌های واقعی در این بررسی انجام نشده است.

`PUBLIC_CACHE_ENABLED=true` کش عمومی کاتالوگ را فعال می‌کند. با `REDIS_URL` خصوصی از Redis استفاده می‌شود. بدون Redis هر نمونه حداکثر ۳۲ مگابایت کش محلی دارد و کلیدها همچنان با نسخهٔ کاتالوگ اعتبارسنجی می‌شوند. کش عمومی شامل نشست و اطلاعات کاربران نیست. کلیدهای نقشه و سایر سرویس‌ها طبق [نمونه محیط API](../../apps/api/.env.example) تکمیل شوند.

برای کلید SMS.ir محدود به IP، IP خروجی ثابت هر برنامه را در لیارا بررسی کنید و فقط همان آدرس‌ها را در فهرست مجاز کلید ثبت کنید. از داخل هر برنامه پذیرش کلید را با `GET /v1/credit` بررسی کنید، سپس ارسال و دریافت یک OTP واقعی را تأیید کنید. [IP خروجی ثابت لیارا](https://docs.liara.ir/paas/details/static-ip/) · [قرارداد SMS.ir](../../docs/architecture/contracts/sms-ir-rest.md)

## ترتیب آماده‌سازی داده

1. backup کامل DB موجود و آزمون restore ایزوله ثبت شود. منشأ واقعی کاتالوگ فعلی مشخص شود؛ کپی workspace ساختگی یا تغییر دستی `data_origin` راه انتقال به live نیست.
2. migrationهای **همین کامیت انتشار** اجرا شوند. ابزار `migrate -dir /app/migrations` در image هست و فایل‌های up را با checksum و قفل تراکنشی اعمال می‌کند. اولین بار که server هنوز بالا نمی‌آید، از محیط اجرایی مدیریتی همان شبکه با همین image استفاده کنید؛ shell نسخه قدیمی ممکن است ابزار/فایل‌ها را نداشته باشد. راه دیگر، `go run ./cmd/migrate -dir ../../db/migrations` از `apps/api` روی ماشین مدیریتی با دسترسی امن به DB و `DATABASE_URL` خصوصی است. **release.sh migration را خودکار اجرا نمی‌کند.**
   قبل از انتشار migration نشست‌ها، روی جدول `public.review_auth_sessions` مجوزهای `SELECT`، `INSERT`، `UPDATE` و `DELETE` را به نقش اجرایی فعلی بدهید. هنگام اولین انتشار این تغییر، دارندگان نشست حافظه‌ای قبلی یک بار دوباره وارد می‌شوند.
   برای انتشار مدیریت سکشن‌ها، ابتدا مهاجرت‌های ۱۵ و ۱۶ را با فایل‌های همان نسخه اجرا کنید و مجوز خواندن و نوشتن جدول‌های جدید را به نقش اجرایی برنامه بدهید. هر دو سطح تا اجرای مهاجرت ۱۴ از محل فعلی سبدها استفاده می‌کنند. پس از تأیید شناسهٔ انتشار روی هر دو دامنه، مهاجرت ۱۴ را اجرا و شمار سبدها و سوابق جلوگیری از تکرار را در همان تراکنش بررسی کنید. مهاجرت ۱۵ جدول نمای بک‌آفیس را می‌سازد و اجرای نخست سرور آن را پر می‌کند. مهاجرت ۱۶ نسخهٔ کش و رویداد بازسازی صفحهٔ اصلی را نگه می‌دارد.
   بعد از بالا آمدن هر دو سطح، `home-sections-import -production` را در یک برنامه با همان دیتابیس زنده اجرا کنید. فرمان قالب ثابت، ترتیب و منابع کاتالوگ و بنر فعلی را در چینش جدید ثبت می‌کند. اگر چینش قبلاً ذخیره شده باشد، اجرای دوباره تغییری ایجاد نمی‌کند. قبل و بعد ترتیب، لینک و تصاویر دسکتاپ و موبایل را مقایسه کنید. در بک‌آفیس، `STOREFRONT_PUBLIC_BASE_URL` باید به دامنهٔ عمومی فروشگاه اشاره کند تا دکمهٔ بازسازی، پاسخ تازه را از همان برنامه دریافت کند.
3. برای DB بدون مدیر، `bootstrap-admin -phone <MOBILE>` با secret موقت `CHERRIVA_BOOTSTRAP_PASSWORD` اجرا و سپس secret حذف شود. رمز نمونه مخزن برای live نیست.
4. بعد از راه‌اندازی workspace live، ابتدا `geography-import -file /app/data/iran-provinces-cities.json -mode live` برای پیش‌نمایش، سپس با `-apply -backup <NEW_PRIVATE_FILE>` ادغام شود. مسیر backup جدید، خصوصی و قابل نوشتن باشد. ابزار و داده در image هستند؛ [شرح حفظ داده‌ها](../../data/iran-geography/README.md).
5. کاتالوگ/تصاویر واقعی، عرضه/موجودی، تقویم/حمل، متن‌های کسب‌وکار و روش‌های پرداخت مجاز کنترل شوند. روشن‌بودن صفحه به معنی انتشار پیش‌نویس تنظیمات نیست. درگاه آنلاین هنوز پیاده‌سازی نشده و با این اصلاح فعال نمی‌شود.

## پالایش کاتالوگ زنده

`catalog-curate` برای پالایش تأییدشدهٔ دسته‌ها و جایگزینی فروشگاه‌های قدیمی است. طرح اجرا شامل ریشه‌ها و جابه‌جایی دسته‌ها، اطلاعات خصوصی حساب‌ها و شمار مورد انتظار داده‌هاست. فایل طرح را خارج از مخزن و با دسترسی خصوصی نگه دارید. اجرای `catalog-curate < plan.json` فقط پیش‌نمایش می‌دهد. بعد از تأیید پیش‌نمایش و تکمیل backup، همان طرح را با `catalog-curate -apply -backup <BACKUP_ID> < plan.json` اعمال کنید. دستور به دیتابیس زنده با خرید بسته نیاز دارد و در صورت تغییر شمار رکوردها یا وجود سابقهٔ پرداخت و استرداد وابسته، متوقف می‌شود. در ادغام عرضه‌ها برای هر تنوع، کمترین قیمت قابل فروش و موجودی همان عرضه حفظ می‌شود. پس از اجرا، شمار و درخت دسته‌ها، عرضه‌ها، عضویت و محدودیت هر فروشگاه، وضعیت سفارش‌ها و بسته‌بودن خرید را بررسی کنید.

## ساخت و انتشار

تغییرات ابتدا در `main` ادغام شوند. اسکریپت همیشه آخرین `origin/main` را fetch می‌کند؛ تغییرهای محلی یا برنچ دیگر منتشر نمی‌شوند. از ریشه مخزن:

```sh
# فقط ساخت image؛ بدون لیارا، migration یا تغییر داده
bash deploy/liara/release.sh all --build-only

# ورود در دستگاه مسئول انتشار؛ توکن داخل مخزن نباشد
npx --yes --package @liara/cli@9.7.0 liara login

# پس از آماده‌سازی محیط و داده بالا
bash deploy/liara/release.sh all
```

مقصد پیش‌فرض storefront است؛ `storefront` و `backoffice` جدا هم قابل استفاده‌اند. هر دو سطح در `all` از یک SHA ساخته می‌شوند. env برنامه مستقیم به validator می‌رود؛ credential چاپ/ذخیره نمی‌شود. انتشار `all` اتمیک نیست: اگر دومی شکست خورد، SHA دو دامنه کنترل و سطح ناموفق جدا منتشر شود.

ساخت مستقیم سورس checkout (تغییرهای محلی را هم می‌بیند):

```sh
docker build --file deploy/liara/Dockerfile --build-arg WEB_SURFACE=storefront --build-arg RELEASE_COMMIT="$(git rev-parse HEAD)" --tag cherriva:local .
```

فقط نام سطح و کامیت عمومی build-arg هستند؛ DB/SMS/کلید هرگز build-arg یا `VITE_*` نباشند. workflowهای تاریخی `deploy-api.yml` و `deploy-backoffice.yml` با context مستقل app جای image مشترک نیستند؛ در بررسی قبلی secret/متغیر مقصد GitHub نداشتند و push به main به‌تنهایی انتشار فعلی لیارا را انجام نمی‌دهد. پیش از فعال‌کردن CI/CD جدید، آن مسیرها تعیین‌تکلیف شوند تا روی مقصد مشترک بازنویسی نکنند.

## کنترل نتیجه و بازیابی

اسکریپت با GET کنترل می‌کند: کامیت/سطح/حالت `release.json`، readiness، فایل JS لاگین، تنظیمات commerce و مسیرهای خصوصی حساب/علاقه‌مندی/سفارش/ارسال با۴۰۱ برای مهمان. HTML به‌جای API و نسخه قدیمی مردودند. کنترل مستقل:

```sh
node deploy/liara/verify-release.mjs https://www.cherriva.ir storefront <FULL_COMMIT_SHA>
node deploy/liara/verify-release.mjs https://backoffice.cherriva.ir backoffice <FULL_COMMIT_SHA>
```

این کنترل جای ورود و خرید واقعی نیست. ابتدا در staging هم‌ارز production، ورود، پروفایل/علاقه‌مندی، سبد/خرید، کیف پول و مدیریت سفارش طبق سناریوهای مصوب آزمایش شوند؛ OTP آزمون و fixture در پاسخ عمومی نباشد. پایداری داده پس از restart، دسترسی فروشگاه و ماندگاری لاگ هم کنترل و شاهد release ثبت شود.

CI ساخت دو سطح و smoke کانتینر ایزوله با `APP_ENV=test` را انجام می‌دهد؛ این override فقط داخل CI است. خطای build/smoke مانع انتشار است. برای بازیابی، release قبلی لیارا با تنظیمات متناظر برگردد؛ برگشت image جای rollback DB نیست و migration مالی کورکورانه down نشود.

سابقه نسخه بررسی۱۴نوامبر و حساب‌های ساختگی در [گزارش مرحله۱](../../docs/delivery/stage-1-progress.md) است و دستور production جاری نیست.

## شاهد بررسی مسیر انتشار — ۲۰۲۶-۱۱-۲۹

در [PR #184](https://github.com/MohamadParsa/marketplace/pull/184)، ۱۱آزمون validator/تشخیص نسخه و syntax Bash محلی موفق شدند. بسته‌بندی واقعی CLI9.7.0 روی snapshot گیت نیز حضور API، دو رابط، بسته‌های مشترک، migration و داده جغرافیا و نبود `.env`/node_modules را تأیید کرد. ساخت محلی Docker به403 دریافت image پایه برخورد کرد؛ [job ساخت CI](https://github.com/MohamadParsa/marketplace/actions/runs/46288364790/job/141426061938) ساخت **هر دو image**، اجرای server کامل در کانتینر ایزوله، کنترل مسیرها و اعتبارسنجی۳۱استان/۱۴۸۱شهر را موفق انجام داد. این شاهد build/smoke است؛ DB/SMS/دامنه و انتشار production را تأیید نمی‌کند.
