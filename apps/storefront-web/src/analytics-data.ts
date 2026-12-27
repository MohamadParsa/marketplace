export type AnalyticsItem = {
  item_id: string;
  item_name?: string;
  item_category?: string;
  price?: number;
  quantity: number;
};

export type AnalyticsPage = {
  page_location: string;
  page_path: string;
  page_title: string;
};

const titles: Record<string, string> = {
  "/": "صفحهٔ اصلی",
  "/category": "دسته‌بندی کالا",
  "/brand": "فهرست برند",
  "/seller": "فهرست فروشگاه",
  "/search": "جست‌وجوی کالا",
  "/offers": "تخفیف‌های ویژه",
  "/login": "ورود",
  "/cart": "سبد خرید",
  "/checkout": "تکمیل خرید",
  "/checkout/payment-result": "نتیجهٔ پرداخت",
  "/compare": "مقایسهٔ کالا",
  "/wallet": "کیف پول",
  "/account": "حساب کاربری",
  "/account/addresses": "نشانی‌های حساب",
  "/account/orders": "سفارش‌های من",
  "/account/orders/detail": "جزئیات سفارش",
  "/account/support": "پشتیبانی",
  "/account/wishlist": "علاقه‌مندی‌ها",
  "/account/recently-viewed": "بازدیدهای اخیر",
  "/product-alerts/confirm": "تأیید اعلان کالا",
  "/info/about": "دربارهٔ چریوا",
  "/info/contact": "تماس با ما",
  "/info/shipping": "شرایط ارسال",
  "/info/returns": "شرایط بازگشت",
  "/info/terms": "قوانین خرید",
  "/info/privacy": "حریم خصوصی",
};

export function cleanAnalyticsPage(origin: string, navigation: string): AnalyticsPage {
  const path = navigation.split(/[?#]/, 1)[0];
  const route = path.match(/^\/product\/(chr-[0-9]{1,14})$/);
  let pagePath = "/not-found";
  let title = "صفحه پیدا نشد";
  if (route || path.startsWith("/product/")) {
    pagePath = route ? path : "/product";
    title = "جزئیات کالا";
  } else {
    if (path.startsWith("/checkout/payment-result/")) pagePath = "/checkout/payment-result";
    else if (path.startsWith("/account/orders/")) pagePath = "/account/orders/detail";
    else if (path.startsWith("/account/support/")) pagePath = "/account/support";
    else if (path.startsWith("/category/")) pagePath = "/category";
    else if (path.startsWith("/brand/")) pagePath = "/brand";
    else if (path.startsWith("/seller/")) pagePath = "/seller";
    else if (Object.prototype.hasOwnProperty.call(titles, path)) pagePath = path;
    title = titles[pagePath] ?? title;
  }
  return {
    page_path: pagePath,
    page_location: origin + pagePath,
    page_title: title + " | چریوا",
  };
}

export function rialFromToman(text: string | undefined): number | undefined {
  if (!text || !/^[0-9]+(?:\.[0-9])?$/.test(text)) return;
  const [whole, fraction = "0"] = text.split(".");
  const rial = Number(whole) * 10 + Number(fraction);
  return Number.isSafeInteger(rial) ? rial : undefined;
}

function publicLabel(text: string | undefined): string | undefined {
  if (!text) return;
  const label = text.replace(/[\u0000-\u001f\u007f]/g, " ").trim();
  const digits = label.replace(/[۰-۹]/g, digit => String(digit.charCodeAt(0) - 0x6f0))
    .replace(/[٠-٩]/g, digit => String(digit.charCodeAt(0) - 0x660));
  if (/@|https?:|www\./i.test(label) || /(?:[0-9][\s().-]*){10,}/.test(digits)) return;
  return Array.from(label).slice(0, 100).join("") || undefined;
}

export function makeAnalyticsItem(
  id: string, name: string | undefined, category: string | undefined, price: number | undefined, quantity: number,
): AnalyticsItem | undefined {
  if (!/^[a-zA-Z0-9_-]{1,100}$/.test(id) || /^[0-9]{10,}$/.test(id) ||
    !Number.isInteger(quantity) || quantity <= 0 || quantity > 99) return;
  return {
    item_id: id,
    item_name: publicLabel(name),
    item_category: publicLabel(category),
    price: price !== undefined && Number.isSafeInteger(price) && price >= 0 ? price : undefined,
    quantity,
  };
}

export function ecommerce(items: AnalyticsItem[]) {
  if (items.length === 0 || items.length > 200) return;
  const value = items.reduce((sum, item) => sum + (item.price ?? 0) * item.quantity, 0);
  if (!Number.isSafeInteger(value)) return;
  return {
    currency: "IRR" as const,
    ...(items.every(item => item.price !== undefined) ? { value } : {}),
    items,
  };
}
