import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import type {
  Cart,
  Config,
  CustomerInfo,
  Prepare,
} from "../../../packages/commerce-client/types";
import { CartResponseGate } from "../../../packages/commerce-client/cart-consistency";
export const apiBase = import.meta.env.VITE_API_BASE_URL ?? "";
const errors: Record<string, string> = {
  product_email_unavailable: "ارسال ایمیل اعلان در حال حاضر فعال نیست.",
  product_email_required: "ابتدا ایمیل را در حساب کاربری ثبت کنید.",
  product_email_rate_limited: "فعلاً امکان ثبت اعلان یا ارسال دوبارهٔ ایمیل تأیید نیست. بعداً امتحان کنید.",
  product_email_expired: "پیوند تأیید ایمیل منقضی یا قبلاً استفاده شده است.",
  shipping_unavailable: "روش یا موعد حمل دیگر در دسترس نیست؛ گزینه‌های تازه را بررسی کنید.",
  slot_full: "ظرفیت موعد انتخاب‌شده تکمیل شده؛ روز و ساعت را دوباره انتخاب کنید.",
  slot_expired: "مهلت رزرو حمل پایان یافته؛ موعد تحویل را دوباره انتخاب کنید.",
  unauthorized: "نشست شما منقضی شده؛ دوباره وارد شوید.",
  invalid_credentials: "شماره موبایل، ایمیل یا رمز عبور درست نیست.",
  forbidden: "اجازه این عملیات را ندارید.",
  voluntary_cancellation_restricted: "انصراف اختیاری از این کالا طبق شرایط زمان خرید محدود است؛ برای خرابی، مرجوعی یا مشکل دیگر با پشتیبانی تماس بگیرید.",
  not_found: "اطلاعات پیدا نشد.",
  state_conflict: "اطلاعات تغییر کرده است؛ تازه‌سازی و دوباره تلاش کنید.",
  insufficient_stock: "موجودی کافی نیست؛ سبد را بررسی کنید.",
  checkout_changed:
    "قیمت یا شرایط سفارش تغییر کرده؛ مبلغ تازه را دوباره بررسی کنید.",
  insufficient_wallet: "موجودی قابل استفاده کیف پول کافی نیست.",
  commerce_unavailable: "سرویس فعلاً پاسخ نداد. در صورت ثبت سفارش، آن را در سفارش‌های من پیگیری کنید.",
  gateway_start_unavailable: "سفارش ثبت شده اما انتقال به درگاه انجام نشد. اگر رزرو معتبر است، از جزئیات همان سفارش دوباره تلاش کنید.",
  gateway_key_unavailable: "اتصال به درگاه فعلاً در دسترس نیست. لطفاً از جزئیات همین سفارش پیگیری کنید.",
  gateway_callback_not_configured: "درگاه از این آدرس قابل اجرا نیست. فروشگاه را از آدرس ثبت‌شدهٔ تست باز کنید.",
  payment_method_not_eligible: "این روش برای مبلغ یا دسته‌های سفارش مجاز نیست.",
  recipient_profile_incomplete:
    "نام و نام خانوادگی و کد ملی معتبر را در پروفایل تکمیل کنید.",
  address_incomplete: "آدرس را ویرایش و پلاک و اطلاعات گیرنده را تکمیل کنید.",
  invalid_profile: "نام، ایمیل یا کد ملی واردشده معتبر نیست.",
  address_unavailable:
    "استان و شهر این آدرس فعال یا معتبر نیست؛ آدرس را ویرایش کنید.",
  withdrawal_credit_unavailable:
    "موجودی قابل برداشت کافی نیست؛ اعتبار فقط‌خرید قابل برداشت نیست.",
  wallet_exceeds_total:
    "اعتبار انتخابی از مبلغ فعلی سفارش بیشتر است؛ مبلغ اعتبار را ویرایش کنید.",
  coupon_invalid: "کد تخفیف نادرست یا غیرفعال است.",
  coupon_expired: "مهلت استفاده از این کد تخفیف پایان یافته است.",
  coupon_not_started: "زمان استفاده از این کد تخفیف هنوز شروع نشده است.",
  coupon_user_limit_reached:
    "سهمیه شما برای استفاده از این کد تخفیف مصرف یا در خرید دیگری رزرو شده است.",
  coupon_quota_reached: "ظرفیت استفاده از این کد تخفیف تکمیل شده است.",
  coupon_no_discount: "این کد برای خرید فعلی مبلغ تخفیفی ایجاد نمی‌کند.",
  coupon_payment_mismatch: "این کد به پرداخت بخشی از همین خرید با روش یا درگاه مجاز نیاز دارد؛ پرداخت کامل از کیف پول یا ماندهٔ صفر واجد شرایط نیست.",
  coupon_sale_mismatch: "این کد برای روش فروش انتخاب‌شده معتبر نیست.",
  coupon_store_mismatch: "هیچ کالایی از فروشگاه‌های مشمول این کد در خرید شما نیست.",
  coupon_not_eligible:
    "این کد تخفیف برای مبلغ، کالاها، تاریخ یا سهمیه این خرید معتبر نیست.",
  invalid_request: "اطلاعات واردشده معتبر نیست.",
  sales_restricted: "امکان خرید و شارژ کیف پول موقتاً محدود است.",
  invalid_receipt: "تصویر رسید معتبر نیست؛ PNG، JPEG یا WebP انتخاب کنید.",
  receipt_too_large: "حجم رسید باید حداکثر ۲ مگابایت باشد.",
};
export class CommerceError extends Error {
  constructor(
    public status: number,
    public code: string,
    message?: string,
  ) {
    super(
      (code === "sales_restricted" && message ? message : errors[code]) ??
        (status === 429
          ? "تعداد تلاش زیاد است؛ کمی بعد دوباره تلاش کنید."
          : "ارتباط برقرار نشد؛ دوباره تلاش کنید."),
    );
  }
}
import { campaignRequestHeaders } from "./campaign-preview";
import { trackCartChange } from "./analytics";

export const operationKey = () => crypto.randomUUID();
export async function call<T>(
  path: string,
  token = "",
  body?: unknown,
  method?: string,
  key?: string,
  guest?: string,
): Promise<T> {
  const response = await fetch(apiBase + path, {
    method: method ?? (body === undefined ? "GET" : "POST"),
    cache: "no-store",
    credentials: "same-origin",
    headers: {
      ...campaignRequestHeaders(),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(guest ? { "X-Cart-Token": guest } : {}),
      ...(body instanceof FormData
        ? {}
        : { "Content-Type": "application/json" }),
      ...(body !== undefined
        ? { "Idempotency-Key": key ?? operationKey() }
        : {}),
    },
    body:
      body === undefined
        ? undefined
        : body instanceof FormData
          ? body
          : JSON.stringify(body),
  });
  if (!response.ok) {
    const value = await response.json().catch(() => ({}));
    if (response.status === 401 && value.code === "unauthorized" && token)
      dispatchEvent(new CustomEvent("cherriva:logout", { detail: token }));
    throw new CommerceError(response.status, value.code ?? "unknown", value.message);
  }
  if (response.status === 204) return undefined as T;
  return response.json();
}
interface Context {
  token: string;
  restoringPaymentSession: boolean;
  cart: Cart | null;
  config: Config | null;
  profile: CustomerInfo | null;
  cartError: string;
  cartBusy: boolean;
  refreshCart: () => Promise<Cart>;
  addFirstGuestOffer: (offerId: string) => Promise<boolean>;
  prepareCheckout: () => Promise<Prepare>;
  currentCart: () => Cart | null;
  mutate: (input: {
    action: string;
    offer_id: string;
    quantity: number;
    version: number;
    new_offer_id?: string;
    review_variant_version?: number;
  }) => Promise<Cart>;
  login: (token: string) => Promise<void>;
  logout: () => void;
  refreshProfile: () => Promise<CustomerInfo>;
}
const CommerceContext = createContext<Context | null>(null);
export function useCommerce() {
  const value = useContext(CommerceContext);
  if (!value) throw Error("Commerce provider missing");
  return value;
}
const guestKey = "cherriva:guest-cart",
  pendingGuestKey = "cherriva:pending-guest-cart";
let activeCustomerToken = "";
type GuestSession = { token: string; initialCart?: Cart };
// Reuse only existing first-party credentials. Reading a public page never
// creates a tracking identifier or guest cart.
export function catalogActivityHeaders(): Record<string, string> {
  const campaign = campaignRequestHeaders();
  try {
    const guest = localStorage.getItem(guestKey);
    return {...campaign, ...(activeCustomerToken ? {Authorization:"Bearer " + activeCustomerToken} : {}),
      ...(!activeCustomerToken && guest ? {"X-Cart-Token":guest} : {})};
  } catch {
    return campaign;
  }
}
export function CommerceProvider({ children }: { children: ReactNode }) {
  const [token, setToken] = useState(
    () => "",
  );
  const [restoringPaymentSession, setRestoringPaymentSession] = useState(() =>
    !token && new URLSearchParams(window.location.search).has("payment") &&
    (window.location.pathname === "/cart" || window.location.pathname === "/wallet" ||
      window.location.pathname.startsWith("/account/orders/") || window.location.pathname.startsWith("/checkout/payment-result/")),
  );
  const paymentSessionRequest = useRef<Promise<string | undefined> | null>(null);
  const tokenRef = useRef(token);
  const [cart, setCart] = useState<Cart | null>(null),
    [config, setConfig] = useState<Config | null>(null),
    [profile, setProfile] = useState<CustomerInfo | null>(null),
    [cartError, setCartError] = useState("");
  const guestPromise = useRef<Promise<GuestSession> | null>(null);
  const cartGate = useRef(new CartResponseGate());
  const [cartBusy, setCartBusy] = useState(false);
  const mutation = useRef<{ signature: string; promise: Promise<Cart> } | null>(null);
  const pendingCartRead = useRef<{ token: string; promise: Promise<Cart> } | null>(null);
  const channel = useRef<BroadcastChannel | null>(null);
  const currentCart = useCallback(() => cartGate.current.current(), []);
  const publishCart = useCallback((ticket: ReturnType<CartResponseGate["begin"]>, value: Cart) => {
    const previous = cartGate.current.current();
    const accepted = cartGate.current.accept(ticket, value);
    if (!accepted) throw new CommerceError(409, "state_conflict");
    if (accepted === value) { setCart(accepted); setCartError(""); }
    if (previous && accepted.version > previous.version) channel.current?.postMessage("changed");
    return accepted;
  }, []);
  const guest = useCallback(async () => {
    const old = localStorage.getItem(guestKey);
    if (old) return { token: old };
    if (!guestPromise.current)
      guestPromise.current = call<{ cart_token: string; cart?: Cart }>(
        "/storefront/cart/guest?include_cart=1",
        "",
        {},
      )
        .then((v) => {
          localStorage.setItem(guestKey, v.cart_token);
          return { token: v.cart_token, initialCart: v.cart };
        })
        .finally(() => {
          guestPromise.current = null;
        });
    return guestPromise.current;
  }, []);
  const loadCart = useCallback(async () => {
    const current = tokenRef.current;
    const ticket = cartGate.current.begin();
    try {
      await mutation.current?.promise.catch(() => {});
      if (!cartGate.current.active(ticket)) throw new CommerceError(409, "state_conflict");
      const session = current ? undefined : await guest();
      const v = session?.initialCart ?? await call<Cart>(
        "/storefront/cart",
        current,
        undefined,
        undefined,
        undefined,
        session?.token,
      );
      return publishCart(ticket, v);
    } catch (e) {
      if (cartGate.current.relevant(ticket)) setCartError((e as Error).message);
      throw e;
    }
  }, [guest, publishCart]);
  const refreshCart = useCallback(() => {
    const token = tokenRef.current;
    if (pendingCartRead.current?.token === token) return pendingCartRead.current.promise;
    const promise = loadCart().finally(() => {
      if (pendingCartRead.current?.promise === promise) pendingCartRead.current = null;
    });
    pendingCartRead.current = { token, promise };
    return promise;
  }, [loadCart]);
  const prepareCheckout = useCallback(async () => {
    const current = tokenRef.current;
    const ticket = cartGate.current.begin();
    await mutation.current?.promise.catch(() => {});
    if (!cartGate.current.active(ticket)) throw new CommerceError(409, "state_conflict");
    const result = await call<Prepare>("/storefront/checkout", current);
    return { ...result, cart: publishCart(ticket, result.cart) };
  }, [publishCart]);
  const clearSession = useCallback((expected: string) => {
    if (!expected || tokenRef.current !== expected) return;
    setToken("");
    activeCustomerToken = "";
    tokenRef.current = "";
    pendingCartRead.current = null;
    cartGate.current.reset();
    setProfile(null);
    setCart(null);
    setCartError("");
  }, []);
  const logout = useCallback(() => {
    const current = tokenRef.current;
    clearSession(current);
    if (current) void call("/storefront/auth/logout", current, {}).catch(() => {});
  }, [clearSession]);
  useEffect(() => {
    const fn = (event: Event) => clearSession((event as CustomEvent<string>).detail);
    addEventListener("cherriva:logout", fn);
    return () => removeEventListener("cherriva:logout", fn);
  }, [clearSession]);
  useEffect(() => {
    const refresh = () => {
      if (tokenRef.current || localStorage.getItem(guestKey)) void refreshCart().catch(() => {});
    };
    const visible = () => { if (document.visibilityState === "visible") refresh(); };
    const bus = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("cherriva:cart-changed");
    channel.current = bus;
    if (bus) bus.onmessage = event => { if (event.data === "changed") refresh(); };
    addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", visible);
    return () => { bus?.close(); channel.current = null; removeEventListener("focus", refresh); document.removeEventListener("visibilitychange", visible); };
  }, [refreshCart]);
  useEffect(() => {
    if (token || localStorage.getItem(guestKey)) void refreshCart().catch(() => {});
    if (token)
      void call<CustomerInfo>("/storefront/account/me", token)
        .then((value) => { if (tokenRef.current === token) setProfile(value); })
        .catch(() => {});
    void call<Config>("/storefront/commerce/config")
      .then(setConfig)
      .catch(() => {});
  }, [token, refreshCart]);
  const refreshProfile = async () => {
    const next = await call<CustomerInfo>(
      "/storefront/account/me",
      tokenRef.current,
    );
    setProfile(next);
    return next;
  };
  const activateSession = useCallback((next: string) => {
    activeCustomerToken = next;
    tokenRef.current = next;
    pendingCartRead.current = null;
    cartGate.current.reset();
    setCart(null);
    setCartError("");
    setProfile(null);
    setToken(next);
  }, []);
  useEffect(() => {
    if (token || restoringPaymentSession) return;
    let active = true;
    void fetch(apiBase + "/storefront/auth/session", { credentials: "same-origin", cache: "no-store" })
      .then(async response => response.ok ? (await response.json() as { token?: string }).token : undefined)
      .then(restored => { if (active && restored && !tokenRef.current) activateSession(restored); })
      .catch(() => undefined);
    return () => { active = false; };
  }, [token, restoringPaymentSession, activateSession]);
  useEffect(() => {
    if (!restoringPaymentSession) return;
    let active = true;
    paymentSessionRequest.current ??= fetch(apiBase + "/storefront/payments/session", {method:"POST", credentials:"same-origin", cache:"no-store"})
      .then(async response => {
        if (!response.ok) return;
        const session: {token?: string} = await response.json();
        return session.token;
      })
      .catch(() => undefined);
    void paymentSessionRequest.current
      .then(restored => {
        if (active && !tokenRef.current && restored) activateSession(restored);
      })
      .finally(() => { if (active) setRestoringPaymentSession(false); });
    return () => { active = false; };
  }, [restoringPaymentSession, activateSession]);
  const login = async (next: string) => {
    await mutation.current?.promise.catch(() => {});
    activateSession(next);
    const old = localStorage.getItem(guestKey);
    if (old) {
      void call("/storefront/cart/merge", next, { guest_token: old }).then(() => {
        if (tokenRef.current !== next) return;
        if (localStorage.getItem(guestKey) === old) localStorage.removeItem(guestKey);
        return refreshCart();
      }).catch(() => {});
    }
  };
  const mutationKeys = useRef(new Map<string, string>());
  const addFirstGuestOffer = async (offerId: string): Promise<boolean> => {
    if (tokenRef.current || localStorage.getItem(guestKey) || guestPromise.current) return false;
    const signature = JSON.stringify(["first-guest-add", offerId]);
    if (mutation.current) {
      if (mutation.current.signature !== signature) return false;
      return (await mutation.current.promise).items.some(item => item.offer_id === offerId);
    }

    const saved = sessionStorage.getItem(pendingGuestKey);
    const previous = saved ? JSON.parse(saved) as { token: string; offerId: string; key: string } : null;
    const token = previous?.token ?? Array.from(crypto.getRandomValues(new Uint8Array(32)), byte =>
      byte.toString(16).padStart(2, "0"),
    ).join("");
    const key = previous?.offerId === offerId ? previous.key : operationKey();
    sessionStorage.setItem(pendingGuestKey, JSON.stringify({ token, offerId, key }));
    const ticket = cartGate.current.begin();
    let added = true;
    const promise = (async () => {
      setCartBusy(true);
      try {
        let value: Cart;
        try {
          value = await call<Cart>("/storefront/cart/guest?initial=1", "", { offer_id: offerId, cart_token: token }, undefined, key);
        } catch (error) {
          // A different first-add may have committed before the browser got its response.
          if (!(error instanceof CommerceError) || error.status !== 409) throw error;
          value = await call<Cart>("/storefront/cart", "", undefined, undefined, undefined, token).catch(() => { throw error; });
          added = false;
        }
        localStorage.setItem(guestKey, token);
        sessionStorage.removeItem(pendingGuestKey);
        const accepted = publishCart(ticket, value);
        if (added) trackCartChange(null, accepted, [offerId]);
        channel.current?.postMessage("changed");
        return accepted;
      } finally {
        mutation.current = null;
        setCartBusy(false);
      }
    })();
    mutation.current = { signature, promise };
    await promise;
    return added;
  };
  const mutate = (input: Parameters<Context["mutate"]>[0]): Promise<Cart> => {
    const currentToken = tokenRef.current;
    const ticket = cartGate.current.begin();
    const signature = JSON.stringify([currentToken, input]);
    if (mutation.current) {
      if (mutation.current.signature === signature)
        return mutation.current.promise;
      return Promise.reject(
        new Error("عملیات قبلی سبد هنوز پایان نیافته است."),
      );
    }
    const before = currentCart();
    let key = mutationKeys.current.get(signature);
    if (!key) {
      key = operationKey();
      mutationKeys.current.set(signature, key);
    }
    const promise = (async () => {
      setCartBusy(true);
      try {
        const v = await call<Cart>(
          "/storefront/cart",
          currentToken,
          input,
          undefined,
          key,
          currentToken ? undefined : (await guest()).token,
        );
        const accepted = publishCart(ticket, v);
        if (input.action !== "review") {
          trackCartChange(before, accepted, [input.offer_id, input.new_offer_id ?? input.offer_id]);
        }
        mutationKeys.current.delete(signature);
        channel.current?.postMessage("changed");
        return accepted;
      } finally {
        mutation.current = null;
        setCartBusy(false);
      }
    })();
    mutation.current = { signature, promise };
    return promise;
  };

  return (
    <CommerceContext.Provider
      value={{
        token,
        restoringPaymentSession,
        cart,
        config,
        profile,
        cartError,
        cartBusy,
        refreshCart,
        addFirstGuestOffer,
        prepareCheckout,
        currentCart,
        refreshProfile,
        mutate,
        login,
        logout,
      }}
    >
      {children}
    </CommerceContext.Provider>
  );
}
