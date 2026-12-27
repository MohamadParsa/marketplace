---
id: DELIVERY-EMALLS-PRODUCT-FEED
status: in-review
owner: product-owner
---

# فید محصولات ایمالز

## آدرس و صفحه‌بندی

نشانی قابل ثبت در ایمالز پس از انتشار [فید محصولات چریوا](https://www.cherriva.ir/emalls/feed/products?page=1&item_per_page=50) است. هر دو روش `GET` و `POST` پذیرفته می‌شوند و پارامترها در Query String قرار می‌گیرند. توکن یا ورود لازم نیست.

- شمارهٔ صفحه از `1` شروع می‌شود. بدون پارامتر، صفحهٔ `1` با حداکثر `50` کالا برمی‌گردد.
- `item_per_page` بین `1` و `500` است. ورودی نامعتبر یا پارامتر تکراری پاسخ `400` دارد.
- پاسخ `application/json; charset=utf-8` شامل `success`، `products`، `total_items`، `pages_count`، `item_per_page` و `page_num` است. صفحهٔ خارج از بازه آرایهٔ خالی و تعداد کل صفحات کاتالوگ را برمی‌گرداند.

## اطلاعات کالا

هر رکورد `id` پایدار، `title`، `price`، `category`، `image`، `is_available` و `url` دارد. `old_price` فقط برای تخفیف معتبر، و `color` و `guarantee` در صورت وجود فرستاده می‌شوند.

قیمت نقدی جاری و مبلغ قبل از تخفیف در پاسخ به تومان‌اند. قیمت و موجودی از ارزان‌ترین عرضهٔ نقدی قابل خرید می‌آیند. کالاهای منتشرشدهٔ ناموجود با `is_available: false` و `price: 0` برمی‌گردند. محصولاتی که نام، دسته یا تصویر عمومی ندارند، پیش از محاسبهٔ تعداد صفحه‌ها کنار گذاشته می‌شوند.

لینک صفحهٔ کالا شامل `utm_source=emalls`، `utm_medium=referral` و `utm_campaign=emalls_product_feed` است. مسیرهای ایران‌مارکت و ترب قرارداد خود را حفظ می‌کنند. [فید ایران‌مارکت](catalog-discovery.md) · [فید ترب](torob-product-feed.md)
