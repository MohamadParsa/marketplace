import type { Cart, CartItem, PurchaseAnalytics } from "../../../packages/commerce-client/types";
import { cleanAnalyticsPage, ecommerce, makeAnalyticsItem, rialFromToman, type AnalyticsItem } from "./analytics-data";

type Consent = "granted" | "denied";
type CommerceEvent = "view_item" | "view_item_list" | "add_to_cart" | "remove_from_cart" | "begin_checkout" | "purchase";
type EventName = CommerceEvent | "page_view" | "login";
type EventData = ReturnType<typeof cleanAnalyticsPage> & {
  currency?: "IRR";
  value?: number;
  items?: AnalyticsItem[];
  method?: "otp" | "password";
  item_list_name?: string;
  transaction_id?: string;
  shipping?: number;
  page_referrer: string;
};
type PendingEvent = { name: EventName; data: EventData; cart?: AnalyticsItem[] };

const consentKey = "cherriva:matomo-consent:v1";
const visitorKey = "cherriva:matomo-visitor:v1";
const siteId = (import.meta.env.VITE_MATOMO_SITE_ID ?? "").trim();
const productionHost = location.hostname === "www.cherriva.ir" || location.hostname === "cherriva.ir";
const loopback = ["localhost", "127.0.0.1", "[::1]"].includes(location.hostname);
const option = import.meta.env.VITE_MATOMO_MODE;
const configured = /^[1-9][0-9]{0,8}$/.test(siteId);
export const analyticsMode = (navigator as Navigator & { globalPrivacyControl?: boolean }).globalPrivacyControl
  ? "off"
  : option === "dry-run" ? (loopback ? "dry-run" : "off")
  : configured && (option === "local" ? loopback :
      (!option || option === "live") && import.meta.env.PROD && productionHost && location.protocol === "https:") ? "live" : "off";

declare global {
  interface Window {
    _paq?: unknown[][];
  }
}

function readConsent(): Consent | undefined {
  if (analyticsMode === "off") return;
  try {
    const value = localStorage.getItem(consentKey);
    return value === "granted" || value === "denied" ? value : undefined;
  } catch {
    return undefined;
  }
}

function analyticsVisitorId() {
  const valid = /^[0-9a-f]{16}$/;
  try {
    const saved = localStorage.getItem(visitorKey);
    if (saved && valid.test(saved)) return saved;
  } catch { /* Continue without persistent storage. */ }
  const bytes = globalThis.crypto?.getRandomValues(new Uint8Array(8));
  if (!bytes) return;
  const id = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
  try { localStorage.setItem(visitorKey, id); } catch { /* Keep this identifier for the active tab. */ }
  return id;
}

function applyTrackerConsent(tracker: unknown[][], value: Consent | undefined) {
  if (value !== "granted") {
    tracker.push(["forgetConsentGiven"]);
    return;
  }
  const visitor = analyticsVisitorId();
  if (visitor) tracker.push(["setVisitorId", visitor]);
  tracker.push(["setConsentGiven"]);
}

let consent = readConsent();
let navigation = "";
let lastPageView = "";
let previousPage = location.origin + "/";
let pageReferrer = location.origin + "/";
let tagRequested = false;
let ready = false;
const pending: PendingEvent[] = [];
const purchases = new Set<string>();
const listeners = new Set<() => void>();

export function getAnalyticsConsent() {
  return consent;
}

export function acceptsAnalytics() {
  return analyticsMode !== "off" && consent === "granted";
}

export function subscribeAnalyticsConsent(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function updateConsent(value: Consent | undefined) {
  if (consent === value) return;
  consent = value;
  if (value !== "granted") {
    pending.length = 0;
    lastPageView = "";
    try { localStorage.removeItem(visitorKey); } catch { /* No persistent storage to clear. */ }
  }
  if (analyticsMode === "live" && window._paq) {
    applyTrackerConsent(window._paq, value);
  }
  for (const listener of listeners) listener();
  if (value === "granted" && navigation) trackNavigation(navigation);
}

export function setAnalyticsConsent(value: Consent) {
  if (analyticsMode === "off") return;
  try { localStorage.setItem(consentKey, value); } catch { /* Continue with the choice for this tab. */ }
  updateConsent(value);
}

if (analyticsMode !== "off") {
  addEventListener("storage", event => {
    if (event.key === consentKey || event.key === null) updateConsent(readConsent());
  });
}

function send(event: PendingEvent) {
  if (consent !== "granted") return;
  if (analyticsMode === "dry-run") {
    console.info("[Cherriva Matomo dry-run]", event.name, JSON.stringify(event.data));
    return;
  }
  const tracker = window._paq;
  if (!tracker) return;
  const { data, name, cart } = event;
  tracker.push(["setCustomUrl", data.page_location], ["setDocumentTitle", data.page_title], ["setReferrerUrl", data.page_referrer]);
  if (name === "page_view") {
    tracker.push(["trackPageView"]);
    return;
  }
  if (name === "purchase" || cart) {
    const items = name === "purchase" ? data.items ?? [] : cart ?? [];
    tracker.push(["clearEcommerceCart"]);
    const products = new Map<string, { item: AnalyticsItem; total: number; quantity: number }>();
    for (const item of items) {
      const current = products.get(item.item_id);
      const total = (item.price ?? 0) * item.quantity;
      if (current) {
        current.total += total;
        current.quantity += item.quantity;
      } else {
        products.set(item.item_id, { item, total, quantity: item.quantity });
      }
    }
    for (const { item, total, quantity } of products.values()) {
      tracker.push(["addEcommerceItem", item.item_id, item.item_name, item.item_category, total / quantity, quantity]);
    }
    if (name === "purchase" && data.value !== undefined) {
      const shipping = data.shipping ?? 0;
      tracker.push(["trackEcommerceOrder", data.transaction_id, data.value + shipping, data.value, 0, shipping]);
    } else {
      tracker.push(["trackEcommerceCartUpdate", items.reduce((total, item) => total + (item.price ?? 0) * item.quantity, 0)]);
    }
  }
  tracker.push(["trackEvent", name === "login" ? "account" : "commerce", name,
    data.method ?? data.item_list_name ?? (name === "view_item" ? data.items?.[0]?.item_id : undefined)]);
}

function deliver(event: PendingEvent) {
  const transactionId = event.data.transaction_id;
  if (!transactionId) {
    send(event);
    return;
  }
  const key = "cherriva:matomo:purchase:" + (analyticsMode === "dry-run" ? "dry-run" : siteId) + ":" + transactionId;
  function once() {
    if (consent !== "granted" || purchases.has(key)) return;
    try {
      if (localStorage.getItem(key)) return;
      localStorage.setItem(key, "1");
    } catch { /* Matomo uses the same order ID across retries. */ }
    purchases.add(key);
    send(event);
  }
  if (navigator.locks) void navigator.locks.request(key, once).catch(once);
  else once();
}

function scheduleTag() {
  if (tagRequested || consent !== "granted") return;
  tagRequested = true;
  function start() {
    if (consent !== "granted") { tagRequested = false; return; }
    window._paq ??= [];
    window._paq.push(
      ["setTrackerUrl", location.origin + "/metrics/matomo.php"],
      ["setSiteId", siteId],
      ["requireConsent"],
      ["disableCookies"],
      ["disableBrowserFeatureDetection"],
      ["setRequestMethod", "POST"],
    );
    applyTrackerConsent(window._paq, consent);
    const script = document.createElement("script");
    script.async = true;
    script.referrerPolicy = "no-referrer";
    script.src = "/metrics/matomo.js";
    script.addEventListener("load", () => {
      ready = true;
      for (const event of pending.splice(0)) deliver(event);
    }, { once: true });
    script.addEventListener("error", () => { pending.length = 0; script.remove(); }, { once: true });
    document.head.append(script);
  }
  function idle() {
    if ("requestIdleCallback" in window) window.requestIdleCallback(start, { timeout: 2000 });
    else setTimeout(start, 0);
  }
  if (document.readyState === "complete") idle();
  else addEventListener("load", idle, { once: true });
}

function publish(name: EventName, data: Omit<EventData, keyof ReturnType<typeof cleanAnalyticsPage> | "page_referrer"> = {}, cart?: AnalyticsItem[]) {
  if (analyticsMode === "off" || consent !== "granted") return;
  const event = { name, data: {
    ...cleanAnalyticsPage(location.origin, navigation || location.pathname),
    ...data,
    page_referrer: pageReferrer,
  }, cart };
  if (analyticsMode === "dry-run" || ready) deliver(event);
  else {
    if (pending.length < 50 || name === "purchase") pending.push(event);
    scheduleTag();
  }
}

export function trackNavigation(url: string) {
  if (analyticsMode === "off") return;
  if (url !== navigation) {
    navigation = url;
    pageReferrer = previousPage;
    const page = cleanAnalyticsPage(location.origin, url);
    previousPage = page.page_location;
  }
  if (consent !== "granted" || lastPageView === url) return;
  lastPageView = url;
  publish("page_view");
}

function trackCommerce(name: CommerceEvent, items: AnalyticsItem[], detail = {}, cart?: AnalyticsItem[]) {
  const payload = ecommerce(items);
  if (payload) publish(name, { ...payload, ...detail }, cart);
}

export function trackItemView(id: string, name: string, category: string, price?: number) {
  if (analyticsMode === "off" || consent !== "granted") return;
  const item = makeAnalyticsItem(id, name, category, price, 1);
  if (item) trackCommerce("view_item", [item]);
}

export function trackItemList(rows: { id: string; name: string; category_name?: string; price: number | null }[], search: boolean) {
  if (analyticsMode === "off" || consent !== "granted") return;
  const items = rows.flatMap(row => {
    const item = makeAnalyticsItem(row.id, row.name, row.category_name, row.price ?? undefined, 1);
    return item ? [item] : [];
  });
  trackCommerce("view_item_list", items, { item_list_name: search ? "جست‌وجوی کالا" : "فهرست محصولات" });
}

function cartItem(line: CartItem, quantity: number) {
  return makeAnalyticsItem(line.product_id, line.name, line.category_name,
    rialFromToman(line.unit_price_toman) ?? rialFromToman(line.previous_price_toman), quantity);
}

export function trackCartChange(before: Cart | null, after: Cart, offers: string[]) {
  if (analyticsMode === "off" || consent !== "granted") return;
  const removed: AnalyticsItem[] = [], added: AnalyticsItem[] = [];
  for (const id of new Set(offers)) {
    const old = before?.items.find(line => line.offer_id === id);
    const next = after.items.find(line => line.offer_id === id);
    const delta = (next?.quantity ?? 0) - (old?.quantity ?? 0);
    const line = delta > 0 ? next : old;
    if (!line || delta === 0) continue;
    const item = cartItem(line, Math.abs(delta));
    if (item) (delta > 0 ? added : removed).push(item);
  }
  if (!removed.length && !added.length) return;
  const cart = after.items.flatMap(line => {
    const item = cartItem(line, line.quantity);
    return item && item.price !== undefined ? [item] : [];
  });
  const snapshot = cart.length === after.items.length ? cart : undefined;
  trackCommerce("remove_from_cart", removed, {}, added.length ? undefined : snapshot);
  trackCommerce("add_to_cart", added, {}, snapshot);
}

export function trackCheckout(cart: Cart) {
  if (analyticsMode === "off" || consent !== "granted" || !cart.can_checkout) return;
  const items = cart.items.flatMap(line => {
    const item = cartItem(line, line.quantity);
    return item ? [item] : [];
  });
  trackCommerce("begin_checkout", items);
}

export function trackPurchase(payload: PurchaseAnalytics | undefined) {
  if (analyticsMode === "off" || consent !== "granted" || !payload || !/^[1-9][0-9]{0,15}$/.test(payload.order_number) ||
    !Number.isSafeInteger(payload.shipping_rial) || payload.shipping_rial < 0 || !Array.isArray(payload.items)) return;
  const items = payload.items.flatMap(line => {
    const item = makeAnalyticsItem(line.product_id, line.name, line.category, line.price_rial, line.quantity);
    return item && item.price !== undefined ? [item] : [];
  });
  if (items.length !== payload.items.length) return;
  trackCommerce("purchase", items, { transaction_id: "cherriva-" + payload.order_number, shipping: payload.shipping_rial });
}

export function trackLogin(method: "otp" | "password") {
  publish("login", { method });
}
