const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const ts = require("typescript");

function readModule(filename) {
  const file = path.join(__dirname, "../src", filename);
  return ts.transpileModule(fs.readFileSync(file, "utf8").replaceAll("import.meta.env", "__analyticsEnv"), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  }).outputText;
}

function simulate({ env = {}, address = "http://localhost:5197/", storage = new Map(), gpc = false } = {}) {
  const events = [], scripts = [], onWindow = new Map(), idle = [];
  const window = { requestIdleCallback: (callback) => idle.push(callback) };
  const doc = {
    readyState: "loading",
    head: { append: script => scripts.push(script) },
    createElement() {
      const callbacks = new Map();
      return {
        addEventListener(name, callback) { callbacks.set(name, callback); },
        trigger(name) { callbacks.get(name)?.(); },
        remove() {},
      };
    },
  };
  const data = {};
  vm.runInNewContext(readModule("analytics-data.ts"), { exports: data });
  const api = {};
  vm.runInNewContext(readModule("analytics.ts"), {
    __analyticsEnv: env,
    require: name => { assert.equal(name, "./analytics-data"); return data; },
    exports: api,
    window,
    document: doc,
    location: new URL(address),
    navigator: { globalPrivacyControl: gpc },
    addEventListener: (name, callback) => onWindow.set(name, callback),
    localStorage: {
      getItem: key => storage.get(key) ?? null,
      setItem: (key, value) => storage.set(key, value),
    },
    setTimeout: callback => idle.push(callback),
    console: { info: (prefix, name, json) => { assert.match(prefix, /dry-run/); events.push({ name, data: JSON.parse(json) }); } },
  });
  return { api, data, events, scripts, onWindow, idle, window };
}

test("production IDs are optional and local/dev never loads a configured live tag", () => {
  for (const settings of [
    { env: { PROD: true, VITE_MATOMO_SITE_ID: "" }, address: "https://www.cherriva.ir/" },
    { env: { PROD: true, VITE_MATOMO_SITE_ID: "1" } },
    { env: { PROD: true, VITE_MATOMO_SITE_ID: "1" }, address: "https://gold.cherriva.ir/" },
    { env: { PROD: false, VITE_MATOMO_SITE_ID: "1" }, address: "https://www.cherriva.ir/" },
    { env: { PROD: true, VITE_MATOMO_SITE_ID: "1" }, address: "https://www.cherriva.ir/", gpc: true },
    { env: { PROD: true, VITE_MATOMO_SITE_ID: "1", VITE_MATOMO_MODE: "dry-run" }, address: "https://www.cherriva.ir/" },
  ]) {
    const sample = simulate(settings);
    sample.api.setAnalyticsConsent("granted");
    sample.api.trackNavigation("/");
    assert.equal(sample.api.analyticsMode, "off");
    assert.equal(sample.scripts.length, 0);
    assert.equal(sample.events.length, 0);
  }
});

test("consent, async tag loading and one manual pageview on each SPA visit", () => {
  const sample = simulate({
    env: { PROD: true, VITE_MATOMO_SITE_ID: "1" },
    address: "https://www.cherriva.ir/checkout/payment-result/1002?payment=private",
  });
  const url = "/checkout/payment-result/1002?payment=private";
  sample.api.trackNavigation(url);
  assert.equal(sample.onWindow.has("load"), false);
  sample.api.setAnalyticsConsent("granted");
  sample.api.trackNavigation(url);
  sample.onWindow.get("load")();
  assert.equal(sample.scripts.length, 0);
  assert.equal(sample.idle.length, 1);
  sample.idle.shift()();
  const script = sample.scripts[0];
  assert.equal(script.async, true);
  assert.equal(script.referrerPolicy, "no-referrer");
  assert.equal(script.src, "/metrics/matomo.js");
  assert.deepEqual(Array.from(sample.window._paq.find(command => command[0] === "setSiteId")), ["setSiteId", "1"]);
  assert.ok(sample.window._paq.some(command => command[0] === "disableCookies"));
  script.trigger("load");
  sample.api.trackNavigation("/cart");
  sample.api.trackNavigation("/cart");
  sample.api.trackNavigation(url);
  const urls = sample.window._paq.filter(command => command[0] === "setCustomUrl");
  assert.deepEqual(Array.from(urls, command => new URL(command[1]).pathname), ["/checkout/payment-result", "/cart", "/checkout/payment-result"]);
  assert.equal(sample.window._paq.filter(command => command[0] === "trackPageView").length, 3);
  assert.doesNotMatch(JSON.stringify(sample.window._paq), /1002|private/);
});

test("dry run sanitizes searches, account URLs, referrers and cart commerce data", () => {
  const { api, data, events, scripts } = simulate({ env: { VITE_MATOMO_MODE: "dry-run" } });
  api.trackNavigation("/search?q=private@example.test&postal_code=1234567890#secret");
  assert.equal(events.length, 0);
  api.setAnalyticsConsent("granted");
  api.trackNavigation("/search?q=private@example.test&postal_code=1234567890#secret");
  api.trackNavigation("/account/orders/1042001?email=private@example.test");
  api.trackLogin("otp");
  const item = { offer_id: "private-offer", product_id: "public-product", name: "هدفون", quantity: 3, unit_price_toman: "1200.5", category_name: "صوتی", store_name: "نام فروشنده" };
  api.trackCartChange({ items: [{ ...item, quantity: 1 }] }, { items: [item] }, ["private-offer"]);
  api.trackCartChange({ items: [item] }, { items: [] }, ["private-offer"]);
  api.trackCheckout({ can_checkout: true, items: [item], guest_token: "private-token" });
  api.trackItemView("public-product", "name@example.test", "صوتی", 200000);
  assert.equal(data.rialFromToman("12.5"), 125);
  assert.equal(data.rialFromToman("1.56"), undefined);
  assert.deepEqual(events.slice(0, 3).map(event => [event.name, event.data.page_path]), [
    ["page_view", "/search"], ["page_view", "/account/orders/detail"], ["login", "/account/orders/detail"],
  ]);
  assert.equal(events[3].data.value, 24010);
  assert.equal(events[3].data.items[0].quantity, 2);
  assert.equal(events[4].data.value, 36015);
  assert.equal(events[5].data.currency, "IRR");
  assert.equal(events[6].data.items[0].item_name, undefined);
  assert.doesNotMatch(JSON.stringify(events), /private|1042001|1234567890|نام فروشنده|name@example/);
  assert.equal(scripts.length, 0);
  api.setAnalyticsConsent("denied");
  api.trackLogin("password");
  assert.equal(events.length, 7);
});

test("purchase deduplication survives refresh and keeps only the paid receipt fields", () => {
  const storage = new Map();
  const env = { VITE_MATOMO_MODE: "dry-run" };
  const first = simulate({ env, storage });
  const purchase = {
    order_number: "1042", shipping_rial: 500,
    items: [{ product_id: "public-product", name: "هدفون", category: "صوتی", price_rial: 10000, quantity: 2 }],
    address: "private-address", payment_token: "private-payment-token",
  };
  first.api.setAnalyticsConsent("granted");
  first.api.trackPurchase(purchase);
  first.api.trackPurchase(purchase);
  const refreshed = simulate({ env, storage });
  refreshed.api.trackPurchase(purchase);
  refreshed.api.trackPurchase(undefined);
  assert.equal(first.events.length, 1);
  assert.equal(refreshed.events.length, 0);
  assert.equal(first.events[0].data.transaction_id, "cherriva-1042");
  assert.equal(first.events[0].data.value, 20000);
  assert.equal(first.events[0].data.shipping, 500);
  assert.doesNotMatch(JSON.stringify(first.events), /private/);
});
