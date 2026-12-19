# تست نفوذ مستقل A01

فایل `a01_access_control_penetration.py` یک تست black-box برای OWASP A01 است. این تست فقط به HTTP متکی است و هیچ package داخلی یا fixture دیتابیس را import نمی‌کند.

## اجرا

برای اجرای دستی، تست را فقط روی یک محیط محلی یا محیط آزمون ایزوله با tokenهای جداگانه اجرا کنید. gate پیش از publish همین تست را داخل image انتشار و با fixture ساختگی اجرا می‌کند و به staging نیاز ندارد. tokenها و شناسه‌ها را از همان محیط در متغیرهای زیر قرار دهید:

```bash
export PENTEST_BASE_URL=http://127.0.0.1:8080
export PENTEST_BACKOFFICE_TOKEN='...'
export PENTEST_VIEWER_TOKEN='...'
export PENTEST_SELLER_TOKEN='...'
export PENTEST_FINANCE_TOKEN='...'
export PENTEST_CUSTOMER_TOKEN='...'
export PENTEST_OTHER_CUSTOMER_TOKEN='...'
export PENTEST_FOREIGN_STORE_ID='store-b'
export PENTEST_FOREIGN_OFFER_ID='offer-b'
export PENTEST_FOREIGN_ORDER_ID='order-b'
export PENTEST_FOREIGN_RECEIPT_ID='receipt-b'
export PENTEST_SESSION_COOKIE='__Host-cherriva-session=...'

python3 tests/security/a01_access_control_penetration.py --strict
```

اگر فقط `PENTEST_BASE_URL` تنظیم شود، بررسی anonymous و هر موردی که credential لازم ندارد اجرا می‌شود. گزینهٔ `--strict` نبود credential یا شناسهٔ لازم را شکست تست حساب می‌کند.

تست‌ها برای endpointهای mutation از شناسه‌های خارجی استفاده می‌کنند و پیش از authorization نباید state را تغییر دهند. آن‌ها را روی production اجرا نکنید.
