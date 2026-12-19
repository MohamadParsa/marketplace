# گزارش بررسی امنیتی بر مبنای OWASP ASVS 5.0.0

## دامنه و روش

این بررسی روی commit `66a2a702170fd252296ba57a58fdcdc990247eff`، شامل APIهای Go، چهار frontend مبتنی بر React، مسیرهای احراز هویت، نشست، مجوز، آپلود، ارتباطات خروجی، هدرهای HTTP و وابستگی‌ها انجام شد. مرجع بررسی [OWASP ASVS 5.0.0](https://github.com/OWASP/ASVS/tree/v5.0.0_release/5.0) است.

این گزارش ارزیابی کد و پیکربندی موجود است و جایگزین آزمون نفوذ، بررسی تنظیمات production و گواهی انطباق رسمی ASVS نیست. چون سطح هدف پروژه مشخص نشده، نتایج L1 به‌عنوان پایه و شکاف‌های L2 و L3 جداگانه گزارش شده‌اند.

## جمع‌بندی

کنترل‌های پایه برای validation، parameterized SQL، جلوگیری از IDOR در مسیرهای بررسی‌شده، sanitization خروجی HTML، ذخیرهٔ امن رمز با bcrypt، تولید token با CSPRNG، محدودیت OTP، session revocation و هدرهای اصلی وجود دارند.

پس از اصلاحات این دور، وضعیت کلی برای ASVS چنین است:

- **L1:** کنترل‌های اصلی کد پیاده شده‌اند و چند مورد عملیاتی خارج از repository باقی است
- **L2:** re-authentication پروفایل، timeout عدم فعالیت، CSP، charset و anti-automation کد اصلاح شده‌اند
- **L3:** ارزیابی کامل انجام نشده و شواهد لازم برای ادعای انطباق وجود ندارد

## یافته‌های قابل اقدام

### [FIXED] تغییر رمز و اطلاعات بازیابی بدون re-authentication

**ASVS 7.5.1، سطح 2**

مسیرهای `PATCH /{surface}/account/profile` اکنون برای حساب‌های دارای رمز، هنگام تغییر password، email یا national ID، `current_password` معتبر درخواست می‌کنند. حساب‌های بدون رمز فقط از نشست OTP فعلی استفاده می‌کنند و تنظیم اولین رمز را انجام می‌دهند.

شاهد کد در [auth_handler.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/auth_handler.go:144) و [service.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/application/auth/service.go:241) قرار دارد.

تأیید email و phone به‌صورت pending هنوز در scope این commit نیست و باید پیش از استفادهٔ این فیلدها برای recovery تکمیل شود.

### [FIXED] نبود بررسی رمزهای افشاشده و رایج

**ASVS 6.2.4 و 6.2.12، سطح 1 و 2**

فهرست ۳۰۰۰ رمز رایج به‌صورت local و بدون ارسال رمز به سرویس ثالث embed شده و برای password change، recovery و temporary password اعمال می‌شود.

شاهد کد در [service.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/application/auth/service.go:273) قرار دارد.

منبع فهرست باید در فرایند نگه‌داری وابستگی‌ها به‌روزرسانی شود.

### [FIXED] نبود inactivity timeout برای نشست‌ها

**ASVS 7.3.1، سطح 2**

نشست‌ها علاوه بر expiration مطلق هشت‌ساعته، `LastActivity` و idle timeout سی‌دقیقه‌ای دارند. هر احراز موفق فعالیت را ثبت می‌کند و نشست idle منقضی می‌شود.

شاهد کد در [service.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/application/auth/service.go:18) و [service.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/application/auth/service.go:482) قرار دارد.

مقدار سی‌دقیقه باید در مستندات عملیاتی و threat model ثبت شود.

### [P2] انتقال token نشست هم در JSON و هم در cookie، به‌صورت باقی‌مانده

**ASVS 3.3.3 و 3.3.4، سطح 2**

در production نام cookie به `__Host-cherriva-session` ارتقا یافته و ویژگی‌های `Secure`, `HttpOnly`, `SameSite=Lax` و `Path=/` دارد. برای سازگاری frontend، همان token هنوز در پاسخ JSON نیز برگردانده می‌شود و معماری cookie-only کامل نشده است.

شاهد کد در [auth_handler.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/auth_handler.go:96) و [auth_handler.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/auth_handler.go:322) قرار دارد.

**اقدام باقی‌مانده**

برای انطباق کامل L2، APIها باید به cookie-only با CSRF protection صریح منتقل شوند یا دلیل مستند برای bearer-in-memory ثبت شود.

### [P2] نبود antivirus یا malware scanning برای فایل‌های آپلودی

**ASVS 5.4.3، سطح 2**

آپلودها محدودیت حجم، بررسی نوع و بازنویسی raster دارند، اما اسکن antivirus یا malware scanning قبل از انتشار فایل وجود ندارد. این موضوع برای banner، icon، payment logo و receipt مسیر مستقلی در کد ندارد.

نمونهٔ مسیرهای آپلود در [banner_handler.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/banner_handler.go:85) و [catalog_icon_handler.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/catalog_icon_handler.go:70) است.

**اقدام لازم**

فایل را ابتدا در quarantine storage نگه‌داری و با scanner مورد اعتماد بررسی کنید. انتشار عمومی فقط پس از نتیجهٔ موفق scan انجام شود.

### [PARTIAL] anti-automation سراسری برای endpointهای پرهزینه

**ASVS 2.4.1، سطح 2**

برای OTP، login، guest cart، review و map lookup محدودیت اختصاصی وجود دارد و اکنون یک limiter عمومی ۶۰۰ درخواست در دقیقه برای هر peer و ۲۰۰۰۰ درخواست در دقیقه برای APIهای داخلی و content اضافه شده است. این limiter in-memory و per-process است و DDoS لایهٔ شبکه یا چند replica را پوشش نمی‌دهد.

**اقدام باقی‌مانده**

برای production، limiter توزیع‌شده یا edge WAF/CDN و trusted proxy برای IP واقعی لازم است.

### [FIXED] CSP با `base-uri 'self'` تنظیم شده است

**ASVS 3.4.3، سطح 2**

سیاست CSP اکنون `base-uri 'none'` و `object-src 'none'` دارد.

شاهد کد در [router.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/router.go:471) قرار دارد.


### [FIXED] پاسخ‌های JSON عمومی charset را صریح اعلام نمی‌کنند

**ASVS 4.1.1، سطح 1**

تابع مشترک `writeJSON` اکنون `Content-Type: application/json; charset=utf-8` می‌فرستد.

شاهد کد در [auth_handler.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/auth_handler.go:384) قرار دارد.


## وضعیت فصل‌ها

| فصل ASVS | نتیجهٔ کد | توضیح کوتاه |
| --- | --- | --- |
| V1 Encoding and Sanitization | جزئی | sanitization HTML و output encoding وجود دارد، اما بررسی کامل همهٔ contextها انجام نشده است |
| V2 Validation and Business Logic | جزئی | schema، body limit، idempotency و limiter عمومی وجود دارد، edge anti-DDoS خارج از کد است |
| V3 Web Frontend Security | جزئی | CSP، nosniff، `base-uri 'none'` و cookie prefix production وجود دارد، token exposure cookie-only باقی است |
| V4 API and Web Service | جزئی | route و authorization سمت سرور هستند، تنظیمات intermediary و production proxy تأیید نشده‌اند |
| V5 File Handling | جزئی | size، magic/type و raster rewrite وجود دارد، malware scanning نیازمند سرویس عملیاتی است |
| V6 Authentication | جزئی | OTP، bcrypt، common-password block، generic errors و throttling وجود دارد، MFA سطح 2 ناقص است |
| V7 Session Management | جزئی | token تصادفی، expiration، revocation، idle timeout و re-auth پروفایل وجود دارد، cookie-only کامل نیست |
| V8 Authorization | مناسب در مسیرهای بررسی‌شده | مجوزها سمت سرور اعمال و چندین negative test موجود است، ارزیابی رسمی matrix کامل انجام نشده است |
| V9 Self-contained Tokens | نامرتبط | سیستم از reference token استفاده می‌کند و JWT ندارد |
| V10 OAuth and OIDC | نامرتبط | OAuth/OIDC در scope فعلی دیده نشد |
| V11 Cryptography | جزئی | bcrypt، AES-GCM و CSPRNG استفاده شده‌اند، inventory و lifecycle کلید مستند نیست |
| V12 Secure Communication | تأییدنشده در production | HSTS در APP_ENV=production فعال است، TLS termination و همهٔ proxyها بررسی نشده‌اند |
| V13 Configuration | جزئی | outbound allowlistهای متعددی وجود دارد، secret manager و rotation policy تأیید نشده است |
| V14 Data Protection | جزئی | redaction و public projection وجود دارد، retention و encryption زیرساختی نیازمند بررسی production است |
| V15 Secure Coding and Architecture | مناسب در بررسی کد | SQL پارامتری، SSRF allowlist و bounded input مشاهده شد |
| V16 Logging and Error Handling | جزئی | operation logging و generic errors وجود دارد، alerting و notification امنیتی تأیید نشده است |
| V17 WebRTC | نامرتبط | WebRTC در پروژه دیده نشد |

## آزمون‌های اجراشده

- `go test ./...`
- `go vet ./...`
- build هر چهار frontend
- `npm audit --audit-level=moderate --json` برای هر چهار frontend با صفر vulnerability
- secret scan روی فایل‌های tracked
- `git diff --check`

## موارد خارج از امکان تأیید از repository

- headerهای واقعی CDN و reverse proxy در production
- HSTS و cookie behavior پس از TLS termination
- CORS واقعی deployment و تنظیمات trusted proxy
- DDoS protection و rate limiting لبهٔ شبکه
- secret manager، rotation و least privilege زیرساخت
- antivirus scanner و quarantine storage عملیاتی

## بررسی OWASP Top 10 نسخهٔ ۲۰۲۵

مرجع دسته‌بندی [OWASP Top 10:2025](https://top10.owasp.org/2025/) است.

| دسته | وضعیت | نتیجهٔ بررسی |
| --- | --- | --- |
| A01 Broken Access Control | مناسب در مسیرهای بررسی‌شده | مجوزها سمت سرور، scope فروشگاه و negative testها وجود دارد. ارزیابی کامل همهٔ resourceها جایگزین آزمون نفوذ نیست |
| A02 Security Misconfiguration | جزئی در edge، کنترل‌شده در کد | CSP، HSTS production، nosniff، Referrer-Policy، MaxHeaderBytes و static path blocking وجود دارد. CORS به originهای HTTPS صریح محدود شده و release verification نبود CORS خصوصی، HSTS، redirect HTTP به HTTPS و بازتاب forwarded host را بررسی می‌کند. نتیجهٔ واقعی TLS termination و trusted proxy همچنان باید از دامنهٔ Liara تأیید شود |
| A03 Software Supply Chain Failures | نیازمند اصلاح | lockfile و `npm ci` در CI وجود دارد، اما workflow انتشار backoffice از `npm install` استفاده می‌کند و CI اجرای `npm audit` یا `govulncheck` ندارد |
| A04 Cryptographic Failures | مناسب در کد، جزئی در عملیات | bcrypt، AES-GCM و CSPRNG استفاده می‌شوند. inventory، rotation و مدیریت چرخهٔ کلیدها از repository قابل تأیید نیست |
| A05 Injection | مناسب در بررسی کد | SQLهای user-facing پارامتری هستند، HTML sanitize می‌شود، خروجی order print با `html/template` ساخته می‌شود و outbound URLها allowlist دارند |
| A06 Insecure Design | جزئی | idempotency، version checks، approval و re-authentication برای بعضی عملیات مالی و مدیریتی وجود دارد. threat model رسمی و کنترل edge ضد DDoS در repository نیست |
| A07 Authentication Failures | جزئی | OTP throttling، password failure limit، common-password block، idle timeout و session revocation وجود دارد. MFA سراسری برای سطح L2 و cookie-only session کامل نیست |
| A08 Software or Data Integrity Failures | مناسب در release code | release verification با commit/surface، migration checksum و lockfile وجود دارد. امضای artifact و provenance مستقل تأیید نشده‌اند |
| A09 Security Logging and Alerting Failures | نیازمند اصلاح | operation log، redaction و retention وجود دارد، اما storage failure فقط به وضعیت داخلی تبدیل می‌شود و alerting امنیتی یا اتصال به incident channel دیده نشد |
| A10 Mishandling of Exceptional Conditions | مناسب در بررسی کد | خطاهای ورودی و providerها عموماً fail closed و generic هستند و timeout و body bound وجود دارد. آزمون chaos و سناریوهای production خارج از scope این بررسی‌اند |

### یافته‌های Top 10 قابل اقدام

#### [P2] نصب غیرقابل تکرار dependency در workflow انتشار backoffice

workflow انتشار از `npm install --legacy-peer-deps` استفاده می‌کند، در حالی که CI از `npm ci` استفاده می‌کند. این تفاوت می‌تواند build production را با نسخه‌ای غیر از lockfile تولید کند.

شاهد در [deploy-backoffice.yml](/Users/mohammad/marketplace_projects/marketplace/.github/workflows/deploy-backoffice.yml:25) و مقایسه با [ci.yml](/Users/mohammad/marketplace_projects/marketplace/.github/workflows/ci.yml:80) قرار دارد.

#### [P2] نبود alerting برای شکست ذخیرهٔ security log

وقتی `OperationLogDir` یا storage لاگ در دسترس نباشد، سیستم recorder جایگزین با وضعیت `storage-unavailable` می‌سازد، اما alert یا توقف انتشار رویداد امنیتی ندارد. این وضعیت می‌تواند شکست logging را بدون اطلاع تیم پنهان کند.

شاهد در [operation_logging.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/bootstrap/operation_logging.go:28) قرار دارد.

### اصلاح A02

`CORS_ALLOWED_ORIGINS` اکنون فقط originهای HTTPS بدون wildcard را می‌پذیرد. discovery ویترین و APIهای عمومی PLP فقط در صورت وجود origin درخواست در allowlist، header CORS برمی‌گردانند. [router.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/router.go:500)، [vitrine.go](/Users/mohammad/marketplace_projects/marketplace/apps/api/internal/transport/http/vitrine.go:15) و [check-env.mjs](/Users/mohammad/marketplace_projects/marketplace/deploy/liara/check-env.mjs:20)

`verify-release.mjs` پس از انتشار HSTS، redirect از HTTP به HTTPS، نبود CORS روی مسیر خصوصی و عدم بازتاب `X-Forwarded-Host` را کنترل می‌کند. این کنترل‌ها بدون دسترسی به دامنهٔ واقعی قابل تأیید نهایی نیستند.

## تست نفوذ مستقل A01

برای A01 یک تست black-box مستقل اضافه شد که از طریق HTTP موارد anonymous access، surface confusion، privilege escalation، cross-store IDOR، foreign customer resource access و cookie-only mutation را بررسی می‌کند. این تست به packageهای داخلی و fixture دیتابیس وابسته نیست و credentialها و شناسه‌ها را از متغیر محیطی می‌گیرد.

راهنمای اجرا در [tests/security/README-fa.md](/Users/mohammad/marketplace_projects/marketplace/tests/security/README-fa.md) و تست در [a01_access_control_penetration.py](/Users/mohammad/marketplace_projects/marketplace/tests/security/a01_access_control_penetration.py) قرار دارد.

## gate پیش از publish

workflowهای deploy API و backoffice اکنون به [a01-security-gate.yml](/Users/mohammad/marketplace_projects/marketplace/.github/workflows/a01-security-gate.yml) وابسته‌اند. این gate همان image و همان commit را در کانتینر ایزوله با fixture تست اجرا می‌کند و سپس تست black-box را روی HTTP واقعی image اجرا می‌کند. در صورت شکست gate، job deploy اجرا نمی‌شود.

این فرایند به staging، production data یا secret واقعی نیاز ندارد. fixture تست فقط برای gate CI استفاده می‌شود و پیش از publish هر دو surface `backoffice` و `storefront` را بررسی می‌کند.

