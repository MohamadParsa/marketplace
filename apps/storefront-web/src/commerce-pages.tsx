import { useVitrine, VitrineLogo, vitrineBrand } from "./storefront-vitrine";
import { CustomerRequests } from "./order-requests";
import { addressText } from "../../../packages/commerce-client/presentation";
import { openOrderPrint, type OrderPrintResponse } from "../../../packages/commerce-client/order-print";
import { checkoutMatchesCart, sameCart } from "../../../packages/commerce-client/cart-consistency";
import { cancellationNotice, warrantyDisplay } from "../../../packages/commerce-client/cancellation";
import { PersianDateField } from "../../../packages/date-controls/persian-date-field";
import { tehranCapacityDate, persianCapacityDate, persianDigits } from "../../../packages/date-controls/calendar";
import { CustomerOrderHistory, CustomerShipments } from "./order-shipments";
import { CustomerPurchaseProgress, CustomerOrderFinance } from "./customer-order-details";
import { OrderItems } from "./order-items";
import { CheckoutSummary, checkoutReviewKey } from "./checkout-summary";
import { WalletTransactions } from "./wallet-transactions";
import { ShippingChoiceCards } from "./shipping-choice-cards";
import { deliveryPromise, shippingCharge } from "../../../packages/commerce-client/shipping-presentation";
import { SocialIcon, usePublicBusiness, businessPages, PurchasePolicyLinks } from "./business-content";
import {TemporaryPassword} from "../../../packages/identity-client/temporary-password";
import { PasswordRecovery, PasswordSettings, type RecoveryChallenge } from "../../../packages/identity-client/password-forms";
import { AddressEditor } from "./address-editor";
import { CheckoutChoiceBadge, CheckoutChoiceCard } from "./checkout-choice-card";
import { GatewayOrderFeedback, OrderPaymentReceipt, type OrderReceipt } from "./checkout-payment-feedback";
import { acceptsAnalytics, trackCheckout, trackLogin, trackPurchase } from "./analytics";
import { CatalogImage } from "./catalog-image";
import { RecommendationRail } from "./recommendations";
import {
  CheckoutAdjustmentBox,
  type AdjustmentFeedback,
} from "./checkout-adjustment-box";
import { dispatchTime } from "./dispatch-time";
import { BusyRegion, LoadingPlaceholder } from "./busy-region";
import { ToggleSwitch } from "./toggle-switch";
import { ChoiceGroup } from "./choice-group";
import { PurchaseControl } from "./purchase-control";
import { PurchaseAccessContext, usePurchaseAccess, usePurchaseAccessStatus } from "./purchase-access";
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { SiteHeader, SiteFooter } from "./home-page";
import { Modal } from "./components";
import { navigate } from "./navigation";
import {
  apiBase,
  call,
  CommerceError,
  operationKey,
  useCommerce,
} from "./commerce";
import {
  label,
  money,
  type Address,
  type Cart,
  type Deposit,
  type Purchase,
  type Prepare,
  type Preview,
  type Quote,
  type QuoteInput,
  type ShippingAvailability,
  type DeliverySelection,
  type Wallet,
  type Method,
  type Province,
} from "../../../packages/commerce-client/types";
export function useAction() {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [notice, setNotice] = useState("");
  const running = useRef(false),
    keys = useRef(new Map<string, string>());
  const run = async (
    work: (key: string) => Promise<void>,
    signature = "action",
  ) => {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setError("");
    setNotice("");
    let key = keys.current.get(signature);
    if (!key) {
      key = operationKey();
      keys.current.set(signature, key);
    }
    try {
      await work(key);
      keys.current.delete(signature);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      running.current = false;
      setBusy(false);
    }
  };
  return { busy, error, notice, setNotice, run, setError };
}
function Feedback({ action }: { action: ReturnType<typeof useAction> }) {
  return (
    <>
      {action.error && (
        <p className="buy-alert" role="alert">
          {action.error}
        </p>
      )}
      {action.notice && (
        <p className="buy-notice" role="status">
          {action.notice}
        </p>
      )}
    </>
  );
}
export function CommerceShell({
  title,
  children,
  checkPurchaseAccess = false,
  checkoutStyle = false,
}: {
  title: string;
  children: ReactNode;
  checkPurchaseAccess?: boolean;
  checkoutStyle?: boolean;
}) {
  const { token } = useCommerce();
  const purchaseAccess = usePurchaseAccessStatus(checkPurchaseAccess, token);
  const site = useVitrine();
  useEffect(() => {
    document.title = title + " | " + (site.kind === "main" ? "Cherriva" : site.name);
    scrollTo(0, 0);
    let meta = document.querySelector<HTMLMetaElement>('meta[name="robots"]');
    if (!meta) {
      meta = document.createElement("meta");
      meta.name = "robots";
      document.head.append(meta);
    }
    meta.content = "noindex,nofollow";
  }, [title, site]);
  return (
    <div className={`launch-home${checkoutStyle ? " cherriva-checkout" : ""}`}>
      <SiteHeader />
      <main className="lh-wrap buy-page">
        <nav className="buy-breadcrumb" aria-label="مسیر صفحه">
          <a href="/">خانه</a>
          <span className="breadcrumb-separator" dir="ltr" aria-hidden="true" />
          <span>{title}</span>
        </nav>
        <h1>{title}</h1>
        {purchaseAccess?.allowed === false && (
          <p className="buy-error" role="status">{purchaseAccess.message}</p>
        )}
        <PurchaseAccessContext.Provider value={purchaseAccess}>
          {children}
        </PurchaseAccessContext.Provider>
      </main>
      <SiteFooter categories={[]} />
    </div>
  );
}
function Input({
  name,
  label: caption,
  ...props
}: {
  name: string;
  label: string;
} & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className="buy-field">
      {caption}
      <input name={name} {...props} />
    </label>
  );
}
function values(event: FormEvent<HTMLFormElement>) {
  event.preventDefault();
  return Object.fromEntries(new FormData(event.currentTarget)) as Record<
    string,
    string
  >;
}
const digits = (s: string) =>
  s.replace(/[۰-۹٠-٩]/g, (c) =>
    String(
      c.charCodeAt(0) - (c >= "۰" ? "۰".charCodeAt(0) : "٠".charCodeAt(0)),
    ),
  );
function safeReturn() {
  const u = new URLSearchParams(location.search).get("return");
  return u &&
    u.startsWith("/") &&
    !u.startsWith("//") &&
    !u.startsWith("/login")
    ? u
    : "/account";
}
function LoginShell({ title, children }: { title: string; children: ReactNode }) {
  const site = useVitrine();
  useEffect(() => {
    document.title = title + " | " + (site.kind === "main" ? "Cherriva" : site.name);
    let robots = document.querySelector<HTMLMetaElement>('meta[name="robots"]');
    if (!robots) {
      robots = document.createElement("meta");
      robots.name = "robots";
      document.head.append(robots);
    }
    robots.content = "noindex,nofollow";
    scrollTo(0, 0);
  }, [title, site]);
  return <main className="launch-home buy-page sf-login-page" dir="rtl">
    <div className="sf-login-shell">
      <a className="sf-login-brand" href="/" aria-label={"بازگشت به فروشگاه " + site.name}>
        <VitrineLogo width={146} height={42} />
      </a>
      {children}
    </div>
  </main>;
}
export function LoginPage() {
  const { name: siteName } = useVitrine();
  const [restricted,setRestricted]=useState<{token:string;method:"password"|"otp"}|null>(null);
  const returnTo = useRef(safeReturn()).current;
  const { token, login } = useCommerce(),
    action = useAction();
  const [identifier, setIdentifier] = useState(""),
    [mode, setMode] = useState<"password" | "otp">("password"),
    [request, setRequest] = useState<{
      request_id: string;
      test_code?: string;
    } | null>(null),
    [resend, setResend] = useState(0),
    [now, setNow] = useState(Date.now()),
    [recover, setRecover] = useState(false);
  const email = identifier.includes("@");
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  useEffect(() => {
    if (token) navigate(returnTo);
  }, [token]);
  const send = () =>
    action.run(async () => {
      const d = await call<{ request_id: string; test_code?: string }>(
        "/storefront/auth/request-otp",
        "",
        { phone: digits(identifier) },
      );
      setRequest(d);
      setResend(Date.now() + 60000);
    }, "otp:" + identifier);
  if(restricted)return <LoginShell title="تعیین رمز شخصی"><TemporaryPassword<{token:string}> token={restricted.token} surface="storefront" base={apiBase} onCancel={()=>setRestricted(null)} onComplete={r=>login(r.token).then(()=>{ trackLogin(restricted.method); navigate(returnTo); })}/></LoginShell>;
  if (recover) return (
    <LoginShell title={"ورود به " + siteName}>
      <div className="buy-panel buy-auth">
        <PasswordRecovery
          identifier={identifier}
          requestCode={(phone) => call<RecoveryChallenge>("/storefront/auth/password-recovery/request-otp", "", { phone })}
          resetPassword={(input) => call<void>("/storefront/auth/password-recovery/reset", "", input)}
          onBack={() => setRecover(false)}
          onDone={(phone) => { setIdentifier(phone); setMode("password"); setRecover(false); }}
        />
      </div>
    </LoginShell>
  );
  return (
    <LoginShell title={"ورود به " + siteName}>
      <BusyRegion busy={action.busy}>
        <section className="buy-panel buy-auth">
          <h1>ورود به {siteName}</h1>
          <p>شماره موبایل یا ایمیل حساب خود را وارد کنید.</p>
          <Input
            name="identifier"
            label="موبایل یا ایمیل"
            autoComplete="username"
            value={identifier}
            onChange={(e) => {
              setIdentifier(e.target.value);
              setRequest(null);
              setRecover(false);
            }}
            dir="ltr"
            required
          />
          {!email && (
            <div className="buy-tabs">
              <button
                type="button" aria-pressed={mode === "password"}
                className={mode === "password" ? "selected" : ""}
                onClick={() => {
                  setMode("password");
                  setRequest(null);
                }}
              >
                ورود با رمز
              </button>
              <button
                type="button" aria-pressed={mode === "otp"}
                className={mode === "otp" ? "selected" : ""}
                onClick={() => setMode("otp")}
              >
                ورود با OTP / ثبت‌نام
              </button>
            </div>
          )}
          {!email && mode === "otp" ? (
            <>
              {request ? (
                <form
                  onSubmit={(e) => {
                    const v = values(e);
                    void action.run(
                      async () => {
                        const r = await call<{ token: string;user?:{PasswordChangeRequired?:boolean} }>(
                          "/storefront/auth/verify-otp",
                          "",
                          {
                            request_id: request.request_id,
                            code: digits(v.code),
                          },
                        );
                        if (r.user?.PasswordChangeRequired) { setRestricted({ token: r.token, method: "otp" }); return; }
                        await login(r.token);
                        trackLogin("otp");
                        navigate(returnTo);
                      },
                      "verify:" + request.request_id,
                    );
                  }}
                >
                  <Input
                    name="code"
                    label="کد تأیید"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    required
                  />
                  {request.test_code && (
                    <p className="buy-note">
                      کد محیط آزمون: <b dir="ltr">{request.test_code}</b>
                    </p>
                  )}
                  <button className="buy-primary" disabled={action.busy}>
                    تأیید و ورود
                  </button>
                </form>
              ) : (
                <p>حساب جدید با تأیید شماره موبایل ساخته می‌شود.</p>
              )}
              <button
                className={request ? "buy-secondary" : "buy-primary"}
                disabled={action.busy || now < resend || !identifier.trim()}
                onClick={send}
              >
                {now < resend
                  ? `ارسال مجدد تا ${Math.ceil((resend - now) / 1000)} ثانیه`
                  : request
                    ? "ارسال مجدد کد"
                    : "دریافت کد تأیید"}
              </button>
            </>
          ) : (
            <form
              onSubmit={(e) => {
                const v = values(e);
                void action.run(async () => {
                  const r = await call<{ token: string; user?: { PasswordChangeRequired?: boolean } }>(
                    "/storefront/auth/password-login",
                    "",
                    { phone: digits(identifier), password: v.password },
                  );
                  if (r.user?.PasswordChangeRequired) { setRestricted({ token: r.token, method: "password" }); return; }
                  await login(r.token);
                  trackLogin("password");
                  navigate(returnTo);
                });
              }}
            >
              <Input
                name="password"
                label="رمز عبور"
                type="password"
                autoComplete="current-password"
                required
              />
              <button
                className="buy-primary"
                disabled={action.busy || !identifier.trim()}
              >
                ورود با رمز عبور
              </button>
            </form>
          )}
          <button type="button" className="buy-link buy-recovery-link" disabled={action.busy} onClick={() => {
            setRequest(null);
            action.setError("");
            setRecover(true);
          }}>رمز عبور را فراموش کرده‌ام</button>
          <Feedback action={action} />
        </section>
      </BusyRegion>
    </LoginShell>
  );
}
export function RequireLogin({ children, showCartNote = true }: { children: ReactNode; showCartNote?: boolean }) {
  const { token, restoringPaymentSession } = useCommerce();
  if (restoringPaymentSession && !token) return <LoadingPlaceholder label="بازیابی نشست پرداخت" />;
  return token ? (
    <>{children}</>
  ) : (
    <section className="buy-panel">
      <h2>برای ادامه وارد حساب شوید</h2>
      {showCartNote && <p>سبد مهمان شما پس از ورود به حساب منتقل می‌شود.</p>}
      <a
        className="buy-primary"
        href={
          "/login?return=" +
          encodeURIComponent(location.pathname + location.search)
        }
      >
        ورود و ادامه
      </a>
    </section>
  );
}
type PendingGatewayPayment = {
  purchase_id: string;
  order_number: string;
  attempt_id: string;
  gateway_name: string;
  amount_toman: string;
  expires_at: string;
};

function PaymentMethodName({method}: {method:Method}) {
  const logo = method.logo_url ?? "/payment-logos/" + (method.id.startsWith("gateway:") ? method.id.slice("gateway:".length) : method.kind);
  return <span className="buy-payment-method-name">
    <img src={apiBase + logo} alt="" width={44} height={44} />
    <b>{method.name}</b>
  </span>;
}

type GatewayStartResponse = {attempt_id?: string; payment_status: string; redirect_url?: string; error_message?: string};

function openPaymentGateway(url: string) {
  const link = document.createElement("a");
  link.href = url;
  link.referrerPolicy = "origin";
  document.body.append(link);
  link.click();
  link.remove();
}

async function startGatewayPayment(token: string, purchaseID: string, attemptID: string, key: string, verifyOnly = false) {
  const result = await call<GatewayStartResponse>(
    "/storefront/checkout/purchases/" + encodeURIComponent(purchaseID) + "/gateway-payment",
    token, { attempt_id: attemptID, ...(verifyOnly ? { verify_only: true } : {}) }, undefined, key,
  );
  if (result.redirect_url) openPaymentGateway(result.redirect_url);
  return result;
}

function PendingGatewayPayments({token}: {token: string}) {
  const [rows, setRows] = useState<PendingGatewayPayment[]>([]);
  const [clock, setClock] = useState(Date.now);
  const action = useAction();
  const access = usePurchaseAccess();
  const load = useCallback(async () => {
    const next = await call<PendingGatewayPayment[]>("/storefront/checkout/pending-payments", token);
    setRows(next);
    setClock(Date.now());
  }, [token]);
  useEffect(() => {
    void load().catch(() => {});
    const timer = window.setInterval(() => setClock(Date.now()), 15000);
    window.addEventListener("pageshow", loadVisiblePayments);
    function loadVisiblePayments() { void load().catch(() => {}); }
    return () => {
      window.clearInterval(timer);
      window.removeEventListener("pageshow", loadVisiblePayments);
    };
  }, [load]);
  const pending = rows.filter(row => Date.parse(row.expires_at) > clock);
  if (!pending.length && !action.error && !action.notice) return null;
  return <section className="buy-panel" aria-label="پرداخت‌های نیمه‌تمام">
    <h2>پرداخت‌های نیمه‌تمام</h2>
    <Feedback action={action} />
    {pending.map(row => <div className="buy-row" key={row.purchase_id}>
      <div>
        <a href={"/account/orders/" + row.order_number}>سفارش {persianDigits(row.order_number)}</a>
        <p>{row.gateway_name} · {money(row.amount_toman)} · مهلت تا {new Date(row.expires_at).toLocaleTimeString("fa-IR", {hour: "2-digit", minute: "2-digit"})}</p>
      </div>
      <button className="buy-primary" disabled={action.busy || access?.allowed === false} onClick={() =>
        void action.run(async key => {
          try {
            const result = await startGatewayPayment(token, row.purchase_id, row.attempt_id, key);
            if (result.redirect_url) return;
            if (result.payment_status === "paid") {
              navigate("/account/orders/" + row.order_number);
              return;
            }
            await load();
            if (result.error_message) action.setError(result.error_message);
            else action.setNotice("درگاه هنوز نتیجه قطعی برنگردانده است.");
          } catch (error) {
            await load().catch(() => {});
            throw error;
          }
        }, "gateway:" + row.purchase_id + ":" + row.attempt_id)
      }>پرداخت مجدد</button>
    </div>)}
  </section>;
}

export function CartPage() {
  const { cart, cartError, refreshCart, mutate, token } = useCommerce(),
    action = useAction();
  useEffect(() => {
    void refreshCart().catch(() => {});
  }, [refreshCart]);
  const [edit, setEdit] = useState<string | null>(null),
    [offers, setOffers] = useState<
      {
        id: string;
        store_name: string;
        price: number;
        available: boolean;
        variant_id?: string;
      }[]
    >([]),
    [variants, setVariants] = useState<
      { id: string; values: { attribute_id: string; value: string }[] }[]
    >([]),
    [variant, setVariant] = useState(""),
    [newOffer, setNewOffer] = useState("");
  const loadOffers = async (product: string, variantID: string) => {
    const d = await call<{
      offers: typeof offers;
      variants: typeof variants;
      selected_variant_id: string;
    }>(
      "/storefront/products/" +
        encodeURIComponent(product) +
        (variantID ? "?variant=" + encodeURIComponent(variantID) : ""),
    );
    setVariants(d.variants);
    setOffers(d.offers);
    setVariant(d.selected_variant_id);
    setNewOffer("");
  };
  return (
    <CommerceShell title="سبد خرید" checkPurchaseAccess>
      {["verification-error", "pending"].includes(new URLSearchParams(location.search).get("payment") ?? "") && <p className="buy-alert" role="status">برگشت درگاه به سفارش قابل تطبیق نبود. وضعیت سفارش را پیش از پرداخت مجدد بررسی کنید.</p>}
      {token && <PendingGatewayPayments key={token} token={token} />}
      <BusyRegion busy={action.busy}>
        <div className="buy-layout">
          <section>
            <Feedback action={action} />
            <button
              className="buy-link"
              disabled={action.busy}
              onClick={() =>
                void action.run(async () => {
                  await refreshCart();
                })
              }
            >
              تازه‌سازی سبد
            </button>
            {cartError && (
              <p role="alert">
                {cartError}{" "}
                <button onClick={() => void refreshCart().catch(() => {})}>
                  تلاش دوباره
                </button>
              </p>
            )}
            {!cart ? (
              <LoadingPlaceholder label="دریافت سبد" />
            ) : cart.items.length ? (
              cart.items.map((item) => (
                <article className="buy-panel buy-cart-row" key={item.offer_id}>
                  <a
                    href={
                      item.product_url +
                      "?variant=" +
                      item.variant_id +
                      "&offer=" +
                      item.offer_id
                    }
                  >
                    <img src={apiBase + item.image_url} alt={item.name} />
                  </a>
                  <div>
                    <a href={item.product_url || undefined}>
                      <h2>{item.name}</h2>
                    </a>
                    <p>{warrantyDisplay(item.variant_label)}</p>
                    {item.cancellation?.blocked&&<p className="buy-alert">{cancellationNotice}</p>}
                    <p>
                      فروشنده: {item.store_name} ·{" "}
                      {dispatchTime(item.lead_days, item.lead_day_basis)}
                    </p>
                    <strong>{item.inactive ? "غیرقابل خرید" : money(item.unit_price_toman)}</strong>
                    {item.review_required && (
                      <div className="buy-alert" role="status">
                        <p>تنوع این کالا تغییر کرده؛ انتخاب قبلی: {item.previous_variant_label || "بدون محور"} · انتخاب فعلی: {item.variant_label || "بدون محور"}</p>
                        <button className="buy-link" disabled={action.busy || !item.available} onClick={() => void action.run(async () => {
                          await mutate({ action: "review", offer_id: item.offer_id, quantity: item.quantity, version: cart.version, review_variant_version: item.variant_version });
                        })}>تأیید انتخاب فعلی</button>
                      </div>
                    )}
                    {item.price_changed && (
                      <p className="buy-alert">
                        قیمت از {money(item.previous_price_toman)} به‌روز شده؛
                        مبلغ قابل پرداخت را در مرحلهٔ پرداخت تأیید کنید.
                      </p>
                    )}
                    {!item.available && (
                      <p className="buy-alert">
                        {item.inactive ? "این محصول غیرفعال و غیرقابل خرید است؛ آن را از سبد حذف کنید." : item.restricted ? "این فروشنده برای دسته یا فروش نقدی این کالا مجوز ندارد؛ فروشنده را تغییر دهید." : "این تعداد یا عرضه فعلاً قابل خرید نیست؛ تعداد یا فروشنده را اصلاح کنید."}
                      </p>
                    )}
                    <div className="buy-row">
                      <PurchaseControl
                        name={item.name}
                        quantity={item.quantity}
                        canIncrease={item.available}
                        busy={action.busy}
                        onChange={(next) =>
                          void action.run(async () => {
                            await mutate({
                              action: next === 0 ? "remove" : "set",
                              offer_id: item.offer_id,
                              quantity: next,
                              version: cart.version,
                            });
                          })
                        }
                      />
                      <button
                        className="buy-link"
                        disabled={action.busy}
                        onClick={() =>
                          void action.run(async () => {
                            await loadOffers(item.product_id, item.variant_id);
                            setEdit(item.offer_id);
                          })
                        }
                      >
                        تغییر تنوع یا فروشنده
                      </button>
                    </div>
                  </div>
                  <strong>{item.inactive ? "—" : money(item.total_toman)}</strong>
                </article>
              ))
            ) : (
              <div className="buy-panel buy-empty">
                <h2>سبد شما خالی است</h2>
                <a href="/">دیدن محصولات</a>
              </div>
            )}
          </section>
          <aside className="buy-panel buy-summary">
            <h2>خلاصه سبد</h2>
            <p>{cart?.item_count ?? 0} کالا</p>
            <div className="buy-total">
              <span>جمع کالاها</span>
              <b>{money(cart?.subtotal_toman ?? "0")}</b>
            </div>
            <p className="buy-note">
              هزینه ارسال هر فروشنده در مرحله بعد مشخص می‌شود.
            </p>
            {cart?.can_checkout && (
              <a className="buy-primary" href="/checkout">
                ادامه و انتخاب آدرس
              </a>
            )}
            <a className="buy-link" href="/">
              ادامه خرید
            </a>
          </aside>
        </div>
        {cart && cart.items.length > 0 && <RecommendationRail placement="cart"
          cartProductIds={cart.items.map(item => item.product_id)} />}
        {edit && cart && (
          <Modal
            busy={action.busy}
            title="انتخاب تنوع و فروشنده"
            onClose={() => setEdit(null)}
          >
            <ChoiceGroup
              label="تنوع"
              value={variant}
              disabled={action.busy}
              options={variants.map((v) => ({
                value: v.id,
                label: v.values.map((x) => x.value).join(" / ") || "پیش‌فرض",
              }))}
              onChange={(id) =>
                void action.run(async () => {
                  await loadOffers(
                    cart.items.find((i) => i.offer_id === edit)!.product_id,
                    id,
                  );
                })
              }
            />
            <ChoiceGroup
              label="فروشنده"
              value={newOffer}
              disabled={action.busy}
              options={offers.map((o) => ({
                value: o.id,
                label: o.store_name,
                detail: o.available ? money(String(o.price / 10)) : "ناموجود",
                disabled: !o.available,
              }))}
              onChange={setNewOffer}
            />
            <p>تغییر تنها با تأیید شما در سبد ثبت می‌شود.</p>
            <button
              className="buy-primary"
              disabled={action.busy || !newOffer}
              onClick={() =>
                void action.run(async () => {
                  await mutate({
                    action: "replace",
                    offer_id: edit,
                    new_offer_id: newOffer,
                    quantity: cart.items.find((i) => i.offer_id === edit)!
                      .quantity,
                    version: cart.version,
                  });
                  setEdit(null);
                })
              }
            >
              تأیید تغییر سبد
            </button>
            <Feedback action={action} />
          </Modal>
        )}
      </BusyRegion>
    </CommerceShell>
  );
}
const emptyAddress: Address = {
  id: "",
  version: 0,
  recipient: "",
  phone: "",
  province: "",
  city: "",
  street: "",
  postal_code: "",
  recipient_self: true,
};
function destinationAvailable(address: Address, geography: Province[]) {
  const norm = (v: string) =>
    v.trim().replace(/ي/g, "ی").replace(/ك/g, "ک").toLowerCase();
  return geography.some(
    (p) =>
      p.active &&
      norm(p.name) === norm(address.province) &&
      p.cities.some((c) => c.active && norm(c.name) === norm(address.city)),
  );
}
export function AddressBook({
  onSelect,
  selected,
}: {
  onSelect?: (id: string, address?: Address) => void;
  selected?: string;
}) {
  const { token, config } = useCommerce(),
    action = useAction(),
    [rows, setRows] = useState<Address[] | null>(null),
    [draft, setDraft] = useState<Address | null>(null);
  const load = useCallback(
    async () =>
      setRows(await call<Address[]>("/storefront/account/addresses", token)),
    [token],
  );
  useEffect(() => {
    if (token)
      void action.run(async () => {
        await load();
      });
  }, [token, load]);
  const geography = config?.geography ?? [];
  return (
    <BusyRegion busy={action.busy}>
      <section>
        <div className="buy-heading">
          <h2>آدرس‌ها</h2>
          <button
            className="buy-secondary"
            onClick={() => setDraft({ ...emptyAddress })}
          >
            افزودن آدرس
          </button>
        </div>
        <Feedback action={action} />
        {rows === null ? (
          <LoadingPlaceholder label="دریافت آدرس‌ها" />
        ) : !rows.length ? (
          <p className="buy-note">هنوز آدرسی ثبت نکرده‌اید.</p>
        ) : (
          <div className={onSelect ? "buy-address-cards" : "buy-address-list"} role={onSelect ? "group" : undefined} aria-label={onSelect ? "انتخاب آدرس تحویل" : undefined}>
            {rows.map((a) => {
              const eligible = destinationAvailable(a, geography) && a.detail_version === 2;
              const chosen = selected === a.id;
              const title = <span className="buy-address-caption">
                <span className="buy-address-pin" aria-hidden="true">
                  <svg viewBox="0 0 24 24" fill="none" width="19" height="19">
                    <path d="M19 10c0 5-7 9-7 9s-7-4-7-9a7 7 0 1 1 14 0Z" stroke="currentColor" strokeWidth="1.7" strokeLinejoin="round" />
                    <circle cx="12" cy="10" r="2.2" stroke="currentColor" strokeWidth="1.7" />
                  </svg>
                </span>
                {a.title || a.recipient} · {a.city}
              </span>;
              const details = <>
                <span className="buy-address-street">{addressText(a)}</span>
                <small className="buy-address-meta">
                  {a.title && a.recipient && <span>گیرنده: {a.recipient}</span>}
                  <span>تماس: <bdi dir="ltr">{a.phone}</bdi></span>
                  <span>کد پستی: <bdi dir="ltr">{a.postal_code}</bdi></span>
                </small>
              </>;
              return <article key={a.id} className={onSelect ? "buy-address-card" : "buy-panel buy-address"} data-selected={onSelect && chosen}>
                {onSelect ? (
                  <CheckoutChoiceCard title={title} selected={chosen} disabled={!eligible}
                    chooserLabel={eligible ? "انتخاب آدرس" : "نیاز به ویرایش"}
                    onChoose={() => { if (!chosen) onSelect(a.id, a); }}>
                    {details}
                  </CheckoutChoiceCard>
                ) : <><h3>{title}</h3>{details}</>}
                {a.detail_version !== 2 && <p className="buy-alert">پلاک و اطلاعات گیرنده را با ویرایش آدرس تکمیل کنید.</p>}
                {!destinationAvailable(a, geography) && <p className="buy-alert">این مقصد برای ارسال فعال نیست. استان و شهر را بررسی کنید.</p>}
                <div className={onSelect ? "buy-address-actions" : "buy-row"}>
                <button type="button" className="buy-link" onClick={() => setDraft(a)}>
                  ویرایش
                </button>
                <button
                  className="buy-link"
                  disabled={action.busy}
                  onClick={() =>
                    void action.run(async (key) => {
                      await call(
                        "/storefront/account/addresses",
                        token,
                        { id: a.id, version: a.version, delete: true },
                        undefined,
                        key,
                      );
                      await load();
                      if (selected === a.id) onSelect?.("");
                    }, "delete-address:" + a.id)
                  }
                >
                  حذف آدرس
                </button>
                </div>
              </article>;
            })}
          </div>
        )}
        {draft && (
          <Modal
            busy={action.busy}
            className="address-modal"
            title={draft.id ? "ویرایش آدرس" : "آدرس جدید"}
            onClose={() => {
              if (!action.busy) setDraft(null);
            }}
          >
            <AddressEditor
              key={draft.id || "new"}
              initial={draft}
              allowOtherRecipient={!!onSelect}
              geography={geography}
              busy={action.busy}
              error={action.error}
              onSave={(input) => {
                void action.run(async (key) => {
                  const saved = await call<Address>(
                    "/storefront/account/addresses",
                    token,
                    input,
                    undefined,
                    key,
                  );
                  await load();
                  onSelect?.(saved.id, saved);
                  setDraft(null);
                }, JSON.stringify(input));
              }}
            />
          </Modal>
        )}
      </section>
    </BusyRegion>
  );
}
export function CheckoutPage() {
  const { token } = useCommerce();
  return (
    <CommerceShell title="تکمیل خرید" checkPurchaseAccess checkoutStyle>
      <RequireLogin>{token && <CheckoutForm />}</RequireLogin>
    </CommerceShell>
  );
}
function CheckoutForm() {
  const purchaseAccess = usePurchaseAccess();
  const { token, cart, cartBusy, cartError, refreshCart, prepareCheckout, currentCart, config } = useCommerce(),
    action = useAction();
  const [prepare, setPrepare] = useState<Prepare | null>(null),
    [address, setAddress] = useState<Address | null>(null),
    [shipping, setShipping] = useState<Record<string, string>>({}),
    [shippingSelections, setShippingSelections] = useState<Record<string, DeliverySelection>>({}),
    [shippingChoices, setShippingChoices] = useState<ShippingAvailability[] | null>(null),
    [shippingLoading, setShippingLoading] = useState(false),
    [shippingError, setShippingError] = useState(""),
    [shippingReload, setShippingReload] = useState(0),
    [preview, setPreview] = useState<Preview | null>(null),
    [method, setMethod] = useState(""),
    [digipayOpen, setDigipayOpen] = useState(false),
    [quote, setQuote] = useState<Quote | null>(null),
    [step, setStep] = useState<1 | 2>(1),
    [couponDraft, setCouponDraft] = useState(""),
    [couponCode, setCouponCode] = useState(""),
    [walletDraft, setWalletDraft] = useState("0"),
    [walletToman, setWalletToman] = useState("0");
  const availableDigipayPlans = preview?.methods.filter(m => m.gateway_provider === "digipay" && m.eligible) ?? [];
  const selectedDigipayPlan = availableDigipayPlans.find(m => m.id === method);
  const [consistencyNotice, setConsistencyNotice] = useState("");
  const [adjustmentFeedback, setAdjustmentFeedback] = useState<
    Partial<Record<"coupon" | "wallet", AdjustmentFeedback>>
  >({});
  const adjustmentSequence = useRef(0);
  const heading = useRef<HTMLHeadingElement>(null);
  const purchaseAttempt = useRef<{quoteId: string; key: string} | null>(null);
  const purchaseID = new URLSearchParams(location.search).get("purchase") ?? "";
  const [oldPurchase, setOldPurchase] = useState<Purchase | null>(null);
  useEffect(() => {
    void action.run(async () => {
      const p = await prepareCheckout();
      setPrepare(p);
      if (purchaseID) {
        const old = await call<Purchase>(
          "/storefront/account/orders/" + purchaseID,
          token,
        );
        setOldPurchase(old);
        setShipping(Object.fromEntries(old.quote.shipments.map(s=>[s.store_id,s.method_id])));
        setShippingSelections(Object.fromEntries(old.quote.shipments.filter(s=>s.delivery?.slot).map(s=>[s.store_id,{date:s.delivery!.capacity_day,window_id:s.delivery!.slot!.window_id}])));

        setAddress(
          p.addresses.find((a) => a.id === old.quote.address.id) ?? null,
        );
      }
    });
  }, [token, purchaseID, prepareCheckout]);
  // Checkout and the header share one monotonic cart. Keep editable choices,
  // but invalidate consent and any response computed from a previous version.
  useEffect(() => {
    if (purchaseID || !prepare || !cart || sameCart(prepare.cart, cart)) return;
    setPrepare(old => old ? { ...old, cart } : old);
    setPreview(null); setQuote(null); setStep(1);
    setShippingChoices(null);
    setConsistencyNotice("سبد خرید تغییر کرد؛ اقلام تازه را بررسی و روش ارسال را دوباره تأیید کنید. اطلاعات واردشده حفظ شده است.");
  }, [cart, prepare, purchaseID]);
  useEffect(() => {
    heading.current?.focus();
  }, [step]);
  const change = () => {
    setPreview(null);
    setMethod("");
    setQuote(null);
    setStep(1);
    setCouponDraft("");
    setCouponCode("");
    setWalletDraft("0");
    setWalletToman("0");
    setAdjustmentFeedback({});
  };
  useEffect(() => {
    if (!address || !prepare || (purchaseID && !oldPurchase)) return;
    let active=true;
    setShippingLoading(true);
    setShippingError("");
    const params=new URLSearchParams({address_id:address.id,...(oldPurchase?{purchase_id:oldPurchase.id}:{})});
    void call<ShippingAvailability[]>("/storefront/checkout/shipping-options?"+params, token).then(rows=>{
      if (!active) return;
      if (!purchaseID && !sameCart(currentCart(), prepare.cart)) return;
      setShippingChoices(rows);
      setShipping(old=>Object.fromEntries(Object.entries(old).filter(([store,id])=>rows.some(r=>r.store_id===store && r.methods.some(m=>m.method.id===id)))));
      setShippingSelections(old=>Object.fromEntries(Object.entries(old).filter(([store,selected])=>rows.some(r=>r.store_id===store && r.methods.some(m=>m.days.some(d=>d.date===selected.date && d.slots.some(s=>s.plan.slot?.window_id===selected.window_id)))))));
    }).catch((e:Error)=>{if(active)setShippingError(e instanceof CommerceError ? e.message : "دریافت موعدهای تحویل انجام نشد؛ ارتباط را بررسی و دوباره تلاش کنید.");}).finally(()=>{if(active)setShippingLoading(false);});
    return ()=>{active=false;};
  },[token,address?.id,address?.version,oldPurchase?.id,prepare?.cart.version,shippingReload]);
  const cartReady = !!prepare && (purchaseID ? !!oldPurchase : sameCart(cart, prepare.cart)) && !cartBusy && !cartError;
  const checkoutStarted = useRef(false);
  useEffect(() => {
    if (checkoutStarted.current || purchaseID || !cartReady || !prepare?.cart.can_checkout || !acceptsAnalytics()) return;
    checkoutStarted.current = true;
    trackCheckout(prepare.cart);
  }, [cartReady, prepare, purchaseID]);
  const shippingGroupsMatch = !!prepare && (purchaseID || JSON.stringify([...new Set(prepare.cart.items.map(i=>i.store_id))].sort()) === JSON.stringify((shippingChoices??[]).map(s=>s.store_id).sort()));
  const shippingReady = cartReady && shippingGroupsMatch && !!shippingChoices?.length && shippingChoices.every(row=>{
    const chosen=row.methods.find(m=>m.method.id===shipping[row.store_id]);
    if (!chosen) return false;
    if (chosen.range) return true;
    const selection=shippingSelections[row.store_id];
    return chosen.days.some(d=>d.open && d.date===selection?.date && d.slots.some(s=>s.plan.slot?.window_id===selection?.window_id));
  });
  const shippingFailure = (error:unknown) => {
    if (error instanceof CommerceError && error.code === "checkout_changed") {
      setPreview(null); setQuote(null); setStep(1); setShippingChoices(null);
      void refreshCart().catch(() => {}); setShippingReload(n=>n+1);
      throw error;
    }
    if (error instanceof CommerceError && ["shipping_unavailable","slot_full","slot_expired","checkout_changed","invalid_request","address_unavailable","address_incomplete"].includes(error.code)) {
      change(); setShipping({}); setShippingSelections({}); setShippingReload(n=>n+1);
    }
    throw error;
  };
  const checkedPreview = (result: Preview) => {
    if (!purchaseID && !checkoutMatchesCart(currentCart(), result.quote)) throw new CommerceError(409, "checkout_changed");
    return result;
  };
  const checkedQuote = (result: Quote) => {
    if (!purchaseID && !checkoutMatchesCart(currentCart(), result)) throw new CommerceError(409, "checkout_changed");
    return result;
  };
  const previewReady = !!preview && (purchaseID || checkoutMatchesCart(cart, preview.quote));
  const quoteReady = !!quote && (purchaseID || checkoutMatchesCart(cart, quote));
  const input: QuoteInput = {
    contract_version: 2,
    coupon_code: couponCode,
    wallet_toman: walletToman,
    cart_version: prepare?.cart.version ?? 0,
    address_id: address?.id ?? "",
    shipping,
    shipping_selections: shippingSelections,
    payment_method_id: method,
    ...(purchaseID ? { purchase_id: oldPurchase?.id ?? purchaseID } : {}),
  };
  const selectPayment = (id: string, digipay = false) => {
    if (method === id) return;
    void action.run(async () => {
      const wallet = id === "gateway:torobpay" ? "0" : input.wallet_toman;
      const updated = await call<Preview>("/storefront/checkout/preview", token, { ...input, payment_method_id: id, wallet_toman: wallet })
        .then(checkedPreview).catch(shippingFailure);
      if (id === "gateway:torobpay") {
        if (!updated.methods.some(candidate => candidate.id === id && candidate.eligible)) {
          throw new Error("ترب‌پی برای مبلغ فعلی سفارش در دسترس نیست. روش پرداخت دیگری را انتخاب کنید.");
        }
        setWalletToman("0");
        setWalletDraft("0");
      }
      setPreview(updated);
      setMethod(id);
      setDigipayOpen(digipay);
      setQuote(null);
    }, "select-payment:" + id);
  };

  const adjust = (scope: "coupon" | "wallet", removing = false) => {
    const feedback = (kind: "success" | "error", text: string) =>
      setAdjustmentFeedback((old) => ({
        ...old,
        [scope]: { id: ++adjustmentSequence.current, kind, text },
      }));
    const normalizedMoney = walletDraft
      .trim()
      .replace(/[۰-۹]/g, (c) => String(c.charCodeAt(0) - 1776))
      .replace(/[٠-٩]/g, (c) => String(c.charCodeAt(0) - 1632));
    if (!removing && scope === "coupon" && !couponDraft.trim()) {
      feedback("error", "کد تخفیف را وارد کنید.");
      return;
    }
    if (
      !removing &&
      scope === "wallet" &&
      (!/^\d+(?:\.\d)?$/.test(normalizedMoney) ||
        !/[1-9]/.test(normalizedMoney))
    ) {
      feedback(
        "error",
        "مبلغی معتبر و بیشتر از صفر وارد کنید؛ واحد مبلغ تومان است.",
      );
      return;
    }
    void action.run(async () => {
      setQuote(null);
      setAdjustmentFeedback((old) => ({ ...old, [scope]: undefined }));
      const code =
        scope === "coupon" ? (removing ? "" : couponDraft.trim()) : couponCode;
      const wallet =
        scope === "wallet" ? (removing ? "0" : normalizedMoney) : walletToman;
      try {
        const result = checkedPreview(await call<Preview>(
          "/storefront/checkout/preview",
          token,
          {
            ...input,
            coupon_code: code,
            wallet_toman: wallet,
            payment_method_id: method,
          },
        ));
        setPreview(result);
        setCouponCode(result.quote.coupon_code ?? "");
        setCouponDraft(result.quote.coupon_code ?? "");
        setWalletToman(result.quote.wallet_selected_toman ?? "0");
        setWalletDraft(result.quote.wallet_selected_toman ?? "0");
        feedback(
          "success",
          removing
            ? scope === "coupon"
              ? "کد تخفیف حذف شد."
              : "استفاده از اعتبار کیف پول لغو شد."
            : scope === "coupon"
              ? "کد تخفیف با موفقیت اعمال شد."
              : "اعتبار کیف پول با موفقیت اعمال شد.",
        );
      } catch (error) {
        if (error instanceof CommerceError && ["shipping_unavailable","slot_full","slot_expired","checkout_changed","invalid_request"].includes(error.code)) shippingFailure(error);
        feedback("error", (error as Error).message);
      }
    });
  };
  const shownQuote = quoteReady && quote ? quote : preview?.quote;
  const placeOrder = () => {
    if (!shownQuote || !cartReady || !previewReady || purchaseAccess?.allowed === false ||
      (!method && shownQuote.funding_toman !== "0")) return;
    void action.run(async () => {
      const frozen = quoteReady && quote ? checkedQuote(quote) : await call<Quote>(
        "/storefront/checkout/quotes", token, input, undefined, operationKey(),
      ).then(checkedQuote).catch(shippingFailure);
      setQuote(frozen);
      // Acknowledge changed terms in this summary before any purchase or gateway request.
      if (checkoutReviewKey(frozen) !== checkoutReviewKey(shownQuote)) {
        action.setNotice("قیمت یا جزئیات سفارش به‌روز شد. خلاصهٔ خرید را دوباره بررسی و سپس ثبت کنید.");
        return;
      }
      if (purchaseAttempt.current?.quoteId !== frozen.id) {
        purchaseAttempt.current = {quoteId:frozen.id,key:operationKey()};
      }
      const key = purchaseAttempt.current.key;
      const result = await call<Purchase>("/storefront/checkout/purchases",token,{
        quote_id:frozen.id,accepted_total_toman:frozen.total_toman,terms_digest:frozen.terms_digest,
      },undefined,key).catch((error:unknown) => {
        if (error instanceof CommerceError && [400,409].includes(error.status)) setQuote(null);
        return shippingFailure(error);
      });
      if (result.status === "confirmed" && result.payment_status === "paid") {
        trackPurchase(result.analytics_purchase);
      }
      if (result.gateway_payment && result.status === "awaiting-confirmation") {
        try {
          const payment = await startGatewayPayment(token,result.id,result.gateway_attempt_id ?? "",key);
          if (payment.redirect_url) return;
          void refreshCart().catch(() => {});
          if (payment.attempt_id) {
            navigate("/checkout/payment-result/" + result.number + "?payment=" + encodeURIComponent(payment.attempt_id));
          } else {
            navigate("/account/orders/" + result.number);
          }
        } catch (failure) {
          void refreshCart().catch(() => {});
          const outcome = failure instanceof CommerceError && failure.code === "gateway_callback_not_configured" ? "callback-origin" : "start-error";
          navigate("/account/orders/" + result.number + "?payment=" + outcome);
        }
        return;
      }
      await refreshCart();
      navigate("/account/orders/" + result.number);
    }, "place-order");
  };
  return (
    <BusyRegion busy={action.busy}>
      <>
        {cartError && <p role="alert">{cartError} <button onClick={()=>void refreshCart().catch(()=>{})}>دریافت دوباره سبد</button></p>}
        {consistencyNotice && <p className="buy-note" role="status">{consistencyNotice}</p>}
        <nav aria-label="مراحل تکمیل خرید">
          <ol className="buy-steps">
            {([
              [1, "۱", "آدرس و ارسال", change],
              [2, "۲", "پرداخت و ثبت سفارش", undefined],
            ] as const).map(([number, digit, label, goBack]) => {
              const complete = number < step;
              const active = number === step;
              const content = <>
                <span className="buy-step-number" aria-hidden="true">{complete ? "✓" : digit}</span>
                <span>{label}</span>
              </>;
              return (
                <li key={number} className={active ? "active" : complete ? "complete" : undefined}
                  aria-current={active ? "step" : undefined}>
                  {complete && goBack
                    ? <button type="button" disabled={action.busy} onClick={goBack}>{content}</button>
                    : content}
                </li>
              );
            })}
          </ol>
        </nav>
        <h2 ref={heading} tabIndex={-1} className="buy-step-title">
          {step === 1 ? "آدرس و روش ارسال" : "پرداخت و ثبت سفارش"}
        </h2>
        <Feedback action={{...action,notice:step === 2 ? "" : action.notice}} />
        {!prepare ? (
          <LoadingPlaceholder label="دریافت شرایط خرید" />
        ) : (
          <div className="buy-layout">
            <section className="buy-wizard-stage" key={step}>
              {step === 1 ? (
                <>
                  <fieldset disabled={action.busy}>
                    <AddressBook
                      selected={address?.id}
                      onSelect={(_id, a) => {
                        setAddress(a ?? null);
                        setShipping({});
                        setShippingSelections({});
                        setShippingChoices(null);
                        change();
                      }}
                    />
                  </fieldset>
                  <section className="buy-panel" aria-label="روش‌های ارسال">
                    <h2>ارسال سفارش شما</h2>
                    {!address ? (
                      <p className="buy-note">
                        ابتدا آدرس تحویل را انتخاب کنید تا روش‌های ارسال همان
                        مقصد نمایش داده شوند.
                      </p>
                    ) : (
                      <BusyRegion busy={shippingLoading} label="دریافت موعدهای تحویل">
                        {!shippingChoices ? <LoadingPlaceholder label="دریافت روش‌های ارسال" className="buy-shipping-loading"/> : shippingChoices.map(row=><ShippingChoiceCards
                          key={row.store_id} row={row} methodID={shipping[row.store_id]} selection={shippingSelections[row.store_id]}
                          items={(oldPurchase?.quote.lines ?? prepare.cart.items).filter(i=>i.store_id===row.store_id)}
                          disabled={action.busy || shippingLoading || !!shippingError}
                          onMethod={id=>{setShipping(old=>({...old,[row.store_id]:id}));setShippingSelections(old=>{const copy={...old};delete copy[row.store_id];return copy;});change();}}
                          onSelection={value=>{setShippingSelections(old=>({...old,[row.store_id]:value}));change();}}
                        />)}
                      </BusyRegion>
                    )}
                    {shippingError && <p className="buy-alert" role="alert">{shippingError}</p>}
                    {address && <button type="button" className="buy-secondary" disabled={action.busy || shippingLoading} onClick={()=>{change();setShippingReload(n=>n+1);}}>دریافت دوبارهٔ موعدهای تحویل</button>}
                    <button
                      className="buy-primary"
                      disabled={
                        action.busy ||
                        !address ||
                        !destinationAvailable(
                          address,
                          config?.geography ?? [],
                        ) ||
                        shippingLoading || !!shippingError || !shippingReady
                      }
                      onClick={() =>
                        void action.run(async () => {
                          const result = await call<Preview>(
                            "/storefront/checkout/preview",
                            token,
                            { ...input, payment_method_id: "" },
                          ).then(checkedPreview).catch(shippingFailure);
                          setPreview(result);
                          setMethod("");
                          setQuote(null);
                          setStep(2);
                        })
                      }
                    >
                      تأیید آدرس و ارسال؛ ادامه به پرداخت
                    </button>
                  </section>
                </>
              ) : (
                previewReady && preview && (
                  <>
                    <button
                      className="buy-link buy-wizard-back"
                      disabled={action.busy}
                      onClick={change}
                    >
                      ← بازگشت به مرحله آدرس و ارسال
                    </button>
                    <CheckoutAdjustmentBox
                      kind="coupon"
                      title="کد تخفیف"
                      busy={action.busy}
                      applied={
                        !!couponCode &&
                        Number(preview.quote.discount_toman ?? "0") > 0
                      }
                      feedback={adjustmentFeedback.coupon}
                      onRemove={() => adjust("coupon", true)}
                      summary={
                        <>
                          مبلغ{" "}
                          <b>{money(preview.quote.discount_toman ?? "0")}</b>{" "}
                          بابت کد <bdi>{couponCode}</bdi> اعمال شده است.
                          {preview.quote.coupon_scope_note&&<small>{preview.quote.coupon_scope_note}</small>}
                        </>
                      }
                    >
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          adjust("coupon");
                        }}
                      >
                        <fieldset
                          className="buy-adjustment-form"
                          disabled={action.busy}
                        >
                          <label className="buy-field">
                            کد تخفیف
                            <input
                              aria-label="کد تخفیف"
                              dir="ltr"
                              value={couponDraft}
                              maxLength={64}
                              onChange={(e) => setCouponDraft(e.target.value)}
                            />
                          </label>
                          <button className="buy-secondary" type="submit">
                            اعمال کد تخفیف
                          </button>
                        </fieldset>
                      </form>
                    </CheckoutAdjustmentBox>
                    {method === "gateway:torobpay" ? <p className="buy-note">
                      با انتخاب ترب‌پی مبلغ قابل پرداخت به‌طور کامل از همان درگاه پرداخت می‌شود.
                    </p> : <CheckoutAdjustmentBox
                      kind="wallet"
                      title="اعتبار کیف پول"
                      subtitle={
                        <>
                          موجودی قابل استفاده:{" "}
                          {money(prepare.wallet_available_toman)}
                        </>
                      }
                      busy={action.busy}
                      applied={Number(walletToman) > 0}
                      feedback={adjustmentFeedback.wallet}
                      onRemove={() => adjust("wallet", true)}
                      summary={
                        <>
                          مبلغ{" "}
                          <b>
                            {money(preview.quote.wallet_selected_toman ?? "0")}
                          </b>{" "}
                          از کیف پول در این خرید استفاده شده است.
                        </>
                      }
                    >
                      <p className="buy-note">
                        مبلغ دلخواه از موجودی قبلی را وارد کنید؛ باقی موجودی
                        مصرف نمی‌شود.
                      </p>
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          adjust("wallet");
                        }}
                      >
                        <fieldset
                          className="buy-adjustment-form"
                          disabled={action.busy}
                        >
                          <label className="buy-field">
                            مبلغ مصرف از کیف پول (تومان)
                            <input
                              aria-label="مبلغ مصرف از کیف پول"
                              inputMode="decimal"
                              value={walletDraft}
                              maxLength={18}
                              onChange={(e) => setWalletDraft(e.target.value)}
                            />
                          </label>
                          <button className="buy-secondary" type="submit">
                            اعمال اعتبار
                          </button>
                        </fieldset>
                      </form>
                    </CheckoutAdjustmentBox>}
                    <section
                      className="buy-panel"
                      aria-label="انتخاب روش پرداخت"
                    >
                      <h2>روش پرداخت</h2>
                      {preview.quote.funding_toman === "0" && (
                        <p className="buy-notice">
                          {preview.quote.total_toman === "0" ? "مبلغ قابل پرداخت صفر است." : "با تأیید نهایی، کل مبلغ از اعتبار انتخاب‌شده پرداخت می‌شود."}
                        </p>
                      )}
                      {preview.quote.funding_toman !== "0" && (
                        <div className="buy-payment-choices">
                          <p className="buy-select-hint">برای انتخاب، روی کارت روش پرداخت بزنید.</p>
                          {preview.methods.filter(m => !m.gateway_plan).map(m => (
                            <CheckoutChoiceCard key={m.id} title={<PaymentMethodName method={m} />}
                              selected={method === m.id} disabled={!m.eligible || action.busy}
                              chooserLabel={m.eligible ? undefined : "در دسترس نیست"}
                              onChoose={() => selectPayment(m.id)}>
                              {m.eligible && m.total_toman && <span className="buy-method-price">
                                {m.sales_method && <small>{m.sales_method.name}</small>}
                                <strong>{money(m.total_toman)}</strong>
                              </span>}
                              {m.gateway_local_live && m.eligible && <small>پرداخت واقعی در صفحهٔ رسمی درگاه</small>}
                              {(m.eligible ? m.instructions : m.reason) && <small>{m.eligible ? m.instructions : m.reason}</small>}
                              {m.max_toman && m.eligible && <small>سقف سفارش: {money(m.max_toman)}</small>}
                            </CheckoutChoiceCard>
                          ))}
                          {availableDigipayPlans.length > 0 && (
                            <section className="buy-digipay-method" aria-label="درگاه دیجی‌پی"
                              data-selected={Boolean(selectedDigipayPlan)} data-expanded={digipayOpen}>
                              <button type="button" className="buy-select-card buy-choice-trigger" data-selected={Boolean(selectedDigipayPlan)}
                                aria-expanded={digipayOpen} aria-controls="checkout-digipay-plans"
                                disabled={action.busy} onClick={() => setDigipayOpen(open => !open)}>
                                <span className="buy-select-card-top">
                                  <strong className="buy-select-card-title buy-digipay-brand">
                                    <img src={apiBase + (availableDigipayPlans[0]?.logo_url ?? "/payment-logos/digipay")} alt="" width={64} height={44} />
                                    درگاه دیجی‌پی
                                  </strong>
                                  <span className="buy-choice-trigger-tools">
                                    <CheckoutChoiceBadge selected={Boolean(selectedDigipayPlan)} idle="طرح‌ها" />
                                    <svg className="buy-choice-chevron" viewBox="0 0 20 20" fill="none" width="17" height="17" aria-hidden="true">
                                      <path d="m5 7 5 5 5-5" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
                                    </svg>
                                  </span>
                                </span>
                                <span className="buy-select-card-details">
                                  {selectedDigipayPlan ? <span className="buy-method-price"><small>{selectedDigipayPlan.name}</small><strong>{money(selectedDigipayPlan.total_toman ?? "0")}</strong></span>
                                    : <small>{availableDigipayPlans[0]?.gateway_local_live ? "صفحهٔ رسمی دیجی‌پی · در درگاه هم وام را انتخاب کنید" : "شبیه‌ساز محلی · یک طرح پرداخت را انتخاب کنید"}</small>}
                                </span>
                              </button>
                              <div id="checkout-digipay-plans" className="buy-digipay-plans" hidden={!digipayOpen}>
                                {availableDigipayPlans.map(m => (
                                  <CheckoutChoiceCard key={m.id} title={m.name} selected={method === m.id} disabled={action.busy}
                                    onChoose={() => selectPayment(m.id, true)}>
                                    <span className="buy-method-price">
                                      {m.sales_method && <small>{m.sales_method.name}</small>}
                                      <strong>{money(m.total_toman ?? "0")}</strong>
                                    </span>
                                  </CheckoutChoiceCard>
                                ))}
                              </div>
                            </section>
                          )}
                        </div>
                      )}
                      {preview.methods.some(m=>m.id===method && m.kind!=="online-gateway") &&
                        <p className="buy-note">تأیید پرداخت دستی پس از بررسی رسید واریز انجام می‌شود.</p>}
                    </section>
                  </>
                )
              )}
            </section>
            <aside className="buy-panel buy-summary buy-checkout-summary">
              <h2>خلاصه خرید</h2>
              {step === 2 && previewReady && shownQuote ? (
                <>
                  <CheckoutSummary quote={shownQuote} />
                  {action.notice && <p className="buy-note" role="status">{action.notice}</p>}
                  <button type="button" className="buy-primary buy-checkout-submit" onClick={placeOrder}
                    disabled={action.busy || !cartReady || purchaseAccess?.allowed === false ||
                      (!method && shownQuote.funding_toman !== "0")}>
                    {shownQuote.payment_method?.kind === "online-gateway" && shownQuote.funding_toman !== "0"
                      ? "ثبت سفارش و ادامه پرداخت" : "ثبت سفارش"}
                  </button>
                </>
              ) : (
                <>
                  <OrderItems lines={(!purchaseID && cart ? cart : prepare.cart).items} />
                  <p>{persianDigits(String((!purchaseID && cart ? cart : prepare.cart).item_count))} کالا</p>
                  <strong className="buy-checkout-subtotal">{money((!purchaseID && cart ? cart : prepare.cart).subtotal_toman)}</strong>
                  <p>
                    هزینه ارسال پس از انتخاب آدرس و روش ارسال محاسبه می‌شود.
                  </p>
                </>
              )}
              <PurchasePolicyLinks keepPageOpen />
              <a href="/cart">بازگشت به سبد</a>
            </aside>
          </div>
        )}
      </>
    </BusyRegion>
  );
}
export function PurchaseStatus({ purchase: p, showCreditSources = true }: { purchase: Purchase; showCreditSources?:boolean }) {
  return (
    <>
      {showCreditSources && !!p.credit_sources?.length && (
        <section
          className="buy-panel buy-credit-sources"
          aria-label="منابع اعتبار این سفارش"
        >
          <h2>منابع اعتبار این سفارش</h2>
          {p.credit_sources.map((c, i) => (
            <article key={c.lot_id + ":" + i}>
              <b>
                {c.title ||
                  (c.kind === "selected-balance"
                    ? "اعتبار قبلی انتخابی"
                    : "وجه جدید این خرید")}
              </b>
              <p>
                {money(c.amount_toman)} ·{" "}
                {c.withdrawable ? "قابل برداشت" : "فقط قابل خرید"} ·{" "}
                {c.status === "posted"
                  ? "مصرف‌شده"
                  : c.status === "held"
                    ? "رزرو"
                    : "آزادشده"}
              </p>
            </article>
          ))}
        </section>
      )}

      <div className="buy-statuses">
        <div>
          <small>وضعیت سفارش</small>
          <strong>{label(p.order_status)}</strong>
        </div>
        <div>
          <small>وضعیت پرداخت</small>
          <strong>{label(p.payment_status)}</strong>
        </div>
      </div>
      {(!p.gateway_payment || p.status !== "awaiting-confirmation") &&
        <p className="buy-note">پیگیری خرید: {label(p.status)}</p>}
      {p.fulfillment_status&&<p className="buy-note">عملیات مرسوله‌ها: {label(p.fulfillment_status)}</p>}
      {p.reason && <p className="buy-alert">{p.reason}</p>}
    </>
  );
}
export function OrderPaymentResultPage({ number, attempt }: { number: string; attempt: string }) {
  const { token } = useCommerce();
  return <CommerceShell title="نتیجهٔ پرداخت" checkoutStyle>
    <RequireLogin showCartNote={false}>
      <OrderPaymentReceiptLoader key={token} number={number} attempt={attempt} token={token} />
    </RequireLogin>
  </CommerceShell>;
}

function readOrderReceipt(token: string, number: string, attempt: string) {
  return call<OrderReceipt>("/storefront/account/orders/" + encodeURIComponent(number) + "/payment-result/" + encodeURIComponent(attempt), token);
}

function OrderPaymentReceiptLoader({ number, attempt, token }: { number: string; attempt: string; token: string }) {
  const [result, setResult] = useState<OrderReceipt>();
  const [error, setError] = useState("");
  useEffect(() => {
    if (!token || !attempt) return;
    let active = true;
    void readOrderReceipt(token, number, attempt).then(
      receipt => {
        if (!active) return;
        setResult(receipt);
        if (receipt.status === "paid") trackPurchase(receipt.analytics_purchase);
      },
      () => { if (active) setError("نتیجهٔ این تلاش پرداخت در دسترس نیست."); },
    );
    return () => { active = false; };
  }, [number, attempt, token]);

  return <div className="buy-order-payment-receipt">
    {error || !attempt ? <section className="buy-panel">
      <p role="alert">{error || "شناسهٔ تلاش پرداخت در دسترس نیست."}</p>
      <a className="buy-link" href="/account/orders">مشاهدهٔ سفارش‌های من</a>
    </section> : result ? <OrderPaymentReceipt receipt={result} />
      : <LoadingPlaceholder label="دریافت نتیجهٔ پرداخت" />}
  </div>;
}

export function OrderPage({ id }: { id?: string }) {
  const { token } = useCommerce();
  return (
    <CommerceShell title={id ? "جزئیات سفارش" : "سفارش‌های من"} checkPurchaseAccess={Boolean(id)} checkoutStyle={Boolean(id)}>
      <RequireLogin>{token && <OrderContent id={id} />}</RequireLogin>
    </CommerceShell>
  );
}
function OrderContent({ id }: { id?: string }) {
  const purchaseAccess = usePurchaseAccess();
  const { token, config } = useCommerce(),
    action = useAction(),
    [rows, setRows] = useState<Purchase[] | null>(null),
    [deposit, setDeposit] = useState(false),
    [reason, setReason] = useState(""),
    [clock, setClock] = useState(Date.now());
  const returnOutcome = new URLSearchParams(location.search).get("payment");
  const load = useCallback(async () => {
    const v = await call<Purchase[] | Purchase>(
      "/storefront/account/orders" + (id ? "/" + encodeURIComponent(id) : ""),
      token,
    );
    setRows(Array.isArray(v) ? v : [v]);
  }, [id, token]);
  useEffect(() => {
    void action.run(async () => {
      await load();
    });
    const timer = setInterval(() => {
      setClock(Date.now());
      void load().catch(() => {});
    }, 15000);
    return () => clearInterval(timer);
  }, [load]);
  function payForOrder(p: Purchase, verifyOnly: boolean) {
    if (!token || (!verifyOnly && purchaseAccess?.allowed !== true)) return;
    void action.run(async key => {
      try {
        const result = await startGatewayPayment(token, p.id, p.gateway_attempt_id ?? "", key, verifyOnly);
        if (result.redirect_url) return;
        try { await load(); } catch { /* A read failure must not mask the payment result. */ }
        if (result.error_message) action.setError(result.error_message);
        else if (result.payment_status === "paid") {
          action.setNotice("پرداخت همین سفارش تأیید شد.");
          const attemptID = result.attempt_id || p.gateway_attempt_id;
          if (attemptID && acceptsAnalytics()) {
            void readOrderReceipt(token, p.number, attemptID).then(receipt => {
              if (receipt.status === "paid") trackPurchase(receipt.analytics_purchase);
            }).catch(() => undefined);
          }
        }
        else if (result.payment_status === "failed") action.setNotice("درگاه پرداخت قبلی را تأیید نکرد. اگر مهلت باقی است می‌توانید دوباره پرداخت کنید.");
      } catch (error) {
        try { await load(); } catch { /* Keep the original operation error. */ }
        throw error;
      }
    }, (verifyOnly ? "order-verify:" : "order-retry:") + p.id + ":" + (p.gateway_attempt_id ?? ""));
  }
  return (
    <BusyRegion busy={action.busy}>
      <>
        <Feedback action={action} />
        <button
          className="buy-secondary"
          disabled={action.busy}
          onClick={() =>
            void action.run(async () => {
              await load();
            })
          }
        >
          تازه‌سازی وضعیت
        </button>
        {rows === null ? (
          <LoadingPlaceholder label="دریافت سفارش" />
        ) : !rows.length ? (
          <div className="buy-panel">هنوز سفارشی ثبت نشده است.</div>
        ) : (
          rows
            .slice()
            .reverse()
            .map((p) => (
              <article className="buy-panel" key={p.id}>
                <div className="buy-order-list-heading"><h2>{id?"سفارش شما":"سفارش "+p.number.replace(/\d/g,d=>"۰۱۲۳۴۵۶۷۸۹"[Number(d)])}</h2>
                {id && p.can_print_invoice && <button className="buy-secondary" type="button" disabled={action.busy}
                  onClick={() => void action.run(() => openOrderPrint(() =>
                    call<OrderPrintResponse>("/storefront/account/orders/"+encodeURIComponent(p.number)+"/invoice",token)))}>
                  چاپ فاکتور
                </button>}
                {id ? <a className="buy-secondary order-view-link" href={"/account/support?order="+encodeURIComponent(p.number)}>پیگیری این سفارش</a> : <a className="buy-primary order-view-link" href={"/account/orders/"+p.number}>مشاهده جزئیات سفارش <span aria-hidden="true">←</span></a>}</div>
                <p className="buy-order-number">
                  شماره سفارش: <b>{p.number.replace(/\d/g,d=>"۰۱۲۳۴۵۶۷۸۹"[Number(d)])}</b>
                </p>
                {p.replacement_for && <p>جایگزین سفارش <a href={"/account/orders/"+encodeURIComponent(p.replacement_for)}>{persianDigits(p.replacement_for)}</a> · بدون دریافت وجه</p>}
                {id && <GatewayOrderFeedback order={p} outcome={returnOutcome} now={clock} busy={action.busy}
                  onRefresh={() => payForOrder(p, true)} />}
                <PurchaseStatus purchase={p} showCreditSources={false} />
                {!id ? (
                  <strong>{money(p.quote.total_toman)}</strong>
                ) : (
                  <div className="buy-layout">
                    <section>
                      <CustomerPurchaseProgress purchase={p}/>
                      <CustomerOrderFinance purchase={p}/>
                      <CustomerShipments id={p.id} orders={p.order_ids} quote={p.quote} version={p.version} onChanged={load}/>
                      <CustomerOrderHistory id={p.id} version={p.version}/>
                      <h3>گیرنده و آدرس</h3>
                      <p>
                        {p.quote.address.recipient} · <bdi dir="ltr">{p.quote.address.phone}</bdi>
                      </p>
                      <p>
                        {addressText(p.quote.address)} · کد پستی <bdi dir="ltr">{p.quote.address.postal_code}</bdi>
                      </p>
                      {p.quote.payment_method.kind !== "online-gateway" && p.deposits.length > 0 && <details className="buy-panel">
                        <summary>رسیدهای واریز</summary>
                        <Deposits rows={p.deposits} token={token} onRefresh={load} />
                      </details>}
                    </section>
                    <aside>
                      <h3>
                        {p.quote.payment_method.name ||
                          "بدون نیاز به تأمین وجه"}
                      </h3>
                      {p.status !== "confirmed" && p.status !== "cancelled" && (
                        <>
                          {!p.gateway_payment && <>
                            <p>
                              موجودی قابل استفاده:{" "}
                              <b>{money(p.wallet_available_toman)}</b>
                            </p>
                            <p>
                              کسری اعتبار: <b>{money(p.shortfall_toman)}</b>
                            </p>
                          </>}
                          {!p.gateway_payment && (p.status === "requires-reconfirmation" ||
                          Date.parse(p.quote.reserved_until) <= clock) ? (
                            <>
                              <p className="buy-alert">
                                رزرو پایان یافته یا شرایط نیاز به بررسی دارد؛
                                واریز دیرهنگام فقط کیف پول را شارژ می‌کند.
                              </p>
                              <a
                                className="buy-primary"
                                href={"/checkout?purchase=" + p.id}
                              >
                                بررسی قیمت و تأیید دوباره
                              </a>
                            </>
                          ) : p.status === "awaiting-confirmation" && Date.parse(p.quote.reserved_until) > clock ? (
                            <p className="buy-notice">
                              رزرو تا{" "}
                              {new Date(
                                p.quote.reserved_until,
                              ).toLocaleTimeString("fa-IR")}{" "}
                              · حدود{" "}
                              {Math.max(
                                0,
                                Math.ceil(
                                  (Date.parse(p.quote.reserved_until) - clock) /
                                    60000,
                                ),
                              )}{" "}
                              دقیقه
                              {p.gateway_payment && !p.gateway_can_check && !["paid", "paid-credit", "paid-external-review"].includes(p.payment_status) && <>
                                {" · "}<button className="buy-primary" type="button" disabled={action.busy || purchaseAccess?.allowed !== true}
                                  onClick={() => payForOrder(p, false)}>پرداخت مجدد</button>
                              </>}
                            </p>
                          ) : null}
                          {p.gateway_payment ? null : p.quote.payment_method.id &&
                          p.quote.payment_method.kind !== "wallet" &&
                          (p.quote.contract_version !== 2 ||
                            p.shortfall_toman !== "0") ? (
                            <button
                              className="buy-primary"
                              onClick={() => setDeposit(true)}
                            >
                              اعلام پرداخت / واریز
                            </button>
                          ) : (
                            <a className="buy-secondary" href="/wallet">
                              شارژ مستقل کیف پول
                            </a>
                          )}
                          {!p.gateway_payment && <p className="buy-note">
                            پس از تأمین اعتبار، منتظر تأیید مستقل تیم بمانید.
                            ثبت رسید یا داشتن اعتبار، پرداخت سفارش محسوب
                            نمی‌شود.
                          </p>}
                        </>
                      )}
                      {p.confirmed_at && <CustomerRequests id={p.id} token={token} onChanged={load}/>}
                      {p.status !== "cancelled" && p.status !== "confirmed" && p.quote.lines && !p.quote.lines.some(line=>line.cancellation?.blocked) && (
                        <form
                          onSubmit={(e) => {
                            e.preventDefault();
                            void action.run(
                              async (key) => {
                                await call(
                                  "/storefront/account/orders/" +
                                    p.id +
                                    "/cancel",
                                  token,
                                  { reason },
                                  undefined,
                                  key,
                                );
                                await load();
                              },
                              "cancel:" + p.id + reason,
                            );
                          }}
                        >
                          <label className="buy-field">
                            دلیل لغو
                            <input
                              value={reason}
                              onChange={(e) => setReason(e.target.value)}
                              required
                              maxLength={1000}
                            />
                          </label>
                          <button
                            className="buy-secondary"
                            disabled={action.busy || p.cancellation_requested}
                          >
                            {p.cancellation_requested
                              ? "درخواست لغو در حال بررسی"
                              : p.status === "confirmed"
                                ? "درخواست لغو سفارش"
                                : "لغو سفارش"}
                          </button>
                        </form>
                      )}
                    </aside>
                  </div>
                )}
                {id && deposit && config && (
                  <Modal title="اعلام پرداخت" onClose={() => setDeposit(false)}>
                    <DepositForm
                      methods={[p.quote.payment_method]}
                      destination={
                        p.quote.payment_method.kind === "card-transfer"
                          ? p.quote.destination
                          : config.destination
                      }
                      purchaseID={p.id}
                      defaultAmount={
                        p.shortfall_toman === "0"
                          ? p.quote.total_toman
                          : p.shortfall_toman
                      }
                      onDone={async () => {
                        setDeposit(false);
                        await load();
                      }}
                    />
                  </Modal>
                )}
              </article>
            ))
        )}
      </>
    </BusyRegion>
  );
}
export function Deposits({
  rows,
  token,
  onRefresh,
}: {
  rows: Deposit[];
  token: string;
  onRefresh: () => Promise<void>;
}) {
  const action = useAction();
  return (
    <BusyRegion busy={action.busy}>
      <>
        <Feedback action={action} />
        {!rows.length ? (
          <p className="buy-note">اعلام واریزی ثبت نشده است.</p>
        ) : (
          rows
            .slice()
            .reverse()
            .map((d) => (
              <div className="buy-deposit" key={d.id}>
                <b>
                  {d.method_name} · {money(d.amount_toman)}
                </b>
                <p>
                  {label(d.status)} · {persianDigits(persianCapacityDate(d.date))} · مرجع {d.reference}
                </p>
                {d.reason && <p>{d.reason}</p>}
                {d.status === "pending" && (
                  <label className="buy-field">
                    {d.receipt_id
                      ? "جایگزینی تصویر رسید (اختیاری)"
                      : "تصویر رسید (اختیاری)"}
                    <input
                      type="file"
                      accept="image/png,image/jpeg,image/webp"
                      disabled={action.busy}
                      onChange={(e) => {
                        const file = e.target.files?.[0];
                        if (!file) return;
                        void action.run(
                          async (key) => {
                            if (file.size > 2 * 1024 * 1024)
                              throw Error("حجم رسید حداکثر ۲ مگابایت است.");
                            const f = new FormData();
                            f.set("file", file);
                            f.set("version", String(d.version));
                            await call(
                              "/storefront/wallet/deposits/" +
                                d.id +
                                "/receipt",
                              token,
                              f,
                              undefined,
                              key,
                            );
                            await onRefresh();
                            action.setNotice(
                              "تصویر رسید ثبت شد؛ واریز همچنان در انتظار بررسی است.",
                            );
                          },
                          "receipt:" + d.id + file.name + file.size,
                        );
                      }}
                    />
                  </label>
                )}
                {d.receipt_id && (
                  <PrivateReceipt id={d.receipt_id} token={token} />
                )}
              </div>
            ))
        )}
      </>
    </BusyRegion>
  );
}
export function PrivateReceipt({
  id,
  token,
  admin = false,
}: {
  id: string;
  token: string;
  admin?: boolean;
}) {
  const [url, setURL] = useState(""),
    [error, setError] = useState("");
  useEffect(() => {
    let active = true,
      object = "";
    fetch(
      apiBase +
        (admin
          ? "/backoffice/commerce/receipts/"
          : "/storefront/wallet/receipts/") +
        id,
      { headers: { Authorization: `Bearer ${token}` }, cache: "no-store" },
    )
      .then(async (r) => {
        if (!r.ok) throw Error("دریافت رسید مجاز نیست یا انجام نشد.");
        const blob = await r.blob();
        if (active) {
          object = URL.createObjectURL(blob);
          setURL(object);
        }
      })
      .catch((e) => {
        if (active) setError(e.message);
      });
    return () => {
      active = false;
      if (object) URL.revokeObjectURL(object);
    };
  }, [id, token, admin]);
  return error ? (
    <p role="alert">{error}</p>
  ) : url ? (
    <a href={url} target="_blank" rel="noreferrer">
      <img className="buy-receipt" src={url} alt="تصویر خصوصی رسید" />
    </a>
  ) : (
    <LoadingPlaceholder label="دریافت رسید" />
  );
}
export function DepositForm({
  methods,
  destination,
  purchaseID,
  defaultAmount = "",
  onDone,
}: {
  methods: Method[];
  destination: {
    id: string;
    card_number: string;
    holder: string;
    bank: string;
  };
  purchaseID?: string;
  defaultAmount?: string;
  onDone: () => Promise<void>;
}) {
  const purchaseAccess = usePurchaseAccess();
  const { token, config } = useCommerce(),
    action = useAction(),
    [method, setMethod] = useState(methods[0]?.id ?? ""),
    [depositDate,setDepositDate]=useState(tehranCapacityDate);
  const chosen = methods.find((m) => m.id === method);
  if (purchaseAccess?.allowed === false) return null;
  return (
    <BusyRegion busy={action.busy}>
      <form
        onSubmit={(e) => {
          const v = values(e),
            input = {
              method_id: method,
              purchase_id: purchaseID,
              destination_id:
                chosen?.kind === "card-transfer" ? destination.id : "",
              amount_toman: digits(v.amount),
              date: v.date,
              reference: digits(v.reference),
            };
          void action.run(async (key) => {
            await call(
              "/storefront/wallet/deposits",
              token,
              input,
              undefined,
              key,
            );
            await onDone();
          }, JSON.stringify(input));
        }}
      >
        <fieldset disabled={action.busy}>
          <ChoiceGroup
            label="روش تأمین اعتبار"
            value={method}
            onChange={setMethod}
            options={methods
              .filter((m) => m.kind !== "wallet")
              .map((m) => ({ value: m.id, label: <PaymentMethodName method={m} /> }))}
          />
          {chosen?.kind === "card-transfer" && (
            <div className="buy-destination">
              <p>شماره کارت مقصد</p>
              <b dir="ltr">{destination.card_number}</b>
              <p>
                {destination.holder} · {destination.bank}
              </p>
            </div>
          )}
          <p>{chosen?.instructions}</p>
          {chosen?.max_toman && (
            <p className="buy-note">سقف این واریز: {money(chosen.max_toman)}</p>
          )}
          <Input
            name="amount"
            label="مبلغ واریز (تومان)"
            inputMode="decimal"
            defaultValue={defaultAmount}
            required
          />
          <PersianDateField
            name="date"
            label="تاریخ واریز"
            value={depositDate}
            onChange={setDepositDate}
            required
          />
          <Input
            name="reference"
            label="شماره پیگیری / مرجع"
            required
            minLength={3}
            maxLength={80}
          />
          <p className="buy-note">
            فقط پرداخت انجام‌شده را اعلام کنید. تصویر رسید را پس از ثبت، در همین
            صفحه می‌توانید اضافه کنید. شارژ پس از بررسی دستی انجام می‌شود.
          </p>
          <Feedback action={action} />
          <button
            className="buy-primary"
            disabled={!method || chosen?.kind === "wallet"}
          >
            ثبت اعلام پرداخت
          </button>
        </fieldset>
      </form>
    </BusyRegion>
  );
}
export function WalletPage() {
  const { token } = useCommerce();
  const transactions=new URLSearchParams(location.search).get("view")==="transactions";
  return (
    <CommerceShell title={transactions?"تراکنش‌های کیف پول":"کیف پول"} checkPurchaseAccess={!transactions}>
      <RequireLogin>{token && (transactions?<WalletTransactions/>:<WalletContent />)}</RequireLogin>
    </CommerceShell>
  );
}
function OnlineWalletTopup({methods, token, onRefresh}: {methods:Method[];token:string;onRefresh:()=>Promise<void>}) {
  const action = useAction();
  const [amount, setAmount] = useState("");
  const [method, setMethod] = useState("");
  const selected = methods.length === 1 ? methods[0] : methods.find(item => item.id === method);
  const number = Number(amount);
  const valid = /^\d+$/.test(amount) && Number.isSafeInteger(number) && number > 0;
  const allowed = (item:Method) => valid && number >= Number(item.min_toman) && (!item.max_toman || number <= Number(item.max_toman));
  return <BusyRegion busy={action.busy}>
    <form onSubmit={event => {
      event.preventDefault();
      if (!selected || !allowed(selected)) return;
      const input = {method_id:selected.id, amount_toman:amount};
      void action.run(async key => {
        const result = await call<GatewayStartResponse>("/storefront/wallet/gateway-payments", token, input, undefined, key);
        if (result.redirect_url) { openPaymentGateway(result.redirect_url); return; }
        await onRefresh();
        if (result.payment_status === "paid") action.setNotice("کیف پول شارژ شد.");
        else action.setError(result.error_message || "اتصال به درگاه کامل نشد. نتیجه را پیش از پرداخت مجدد بررسی کنید.");
      }, JSON.stringify(input));
    }}>
      <fieldset disabled={action.busy}>
        <label className="buy-field">
          <span>مبلغ شارژ (تومان)</span>
          <input required inputMode="numeric" value={amount} onChange={event => setAmount(digits(event.target.value).replace(/[,،٬\s]/g,""))} />
        </label>
        <fieldset>
          <legend>درگاه پرداخت</legend>
          {methods.map(item => <label key={item.id} className="buy-choice">
            <input type="radio" name="wallet_gateway" checked={selected?.id === item.id}
              onChange={() => setMethod(item.id)} disabled={valid && !allowed(item)} />
            <span>
              <PaymentMethodName method={item}/>
              {valid && !allowed(item) && <small>این مبلغ در محدودهٔ مجاز درگاه نیست.</small>}
            </span>
          </label>)}
        </fieldset>
        <Feedback action={action} />
        <button className="buy-primary" disabled={!selected || !allowed(selected)}>رفتن به درگاه</button>
      </fieldset>
    </form>
  </BusyRegion>;
}

function WalletContent() {
  const purchaseAccess = usePurchaseAccess();
  const { token } = useCommerce(),
    action = useAction(),
    [wallet, setWallet] = useState<Wallet | null>(null),
    [topup, setTopup] = useState(false),
    [manualDeposit, setManualDeposit] = useState(false),
    [refund, setRefund] = useState(false);
  const onlineMethods = wallet?.online_topup_methods ?? [];
  const attempt = new URLSearchParams(location.search).get("attempt");
  const returnedTopup = wallet?.gateway_topups?.find(item => item.id === attempt);
  const load = useCallback(
    async () => setWallet(await call<Wallet>("/storefront/wallet", token)),
    [token],
  );
  useEffect(() => {
    void action.run(async () => {
      await load();
    });
  }, [load]);
  return (
    <BusyRegion busy={action.busy}>
      <>
        <Feedback action={action} />
        <button
          className="buy-secondary"
          disabled={action.busy}
          onClick={() =>
            void action.run(async () => {
              await load();
            })
          }
        >
          تازه‌سازی کیف پول
        </button>
        {!wallet ? (
          <LoadingPlaceholder label="دریافت کیف پول" />
        ) : (
          <>
            {returnedTopup && <p className={returnedTopup.status === "paid" ? "buy-notice" : "buy-alert"} role="status">
              {returnedTopup.status === "paid" ? "کیف پول به مبلغ " + money(returnedTopup.amount_toman) + " شارژ شد." :
                returnedTopup.status === "failed" ? "پرداخت شارژ کیف پول ناموفق بود." :
                returnedTopup.status === "gateway-error" ? "در تأیید پرداخت شارژ کیف پول خطا رخ داد." : "نتیجهٔ شارژ کیف پول در انتظار تأیید است."}
              {returnedTopup.error_message && <small>{returnedTopup.error_message}</small>}
            </p>}
            <div className="buy-wallet-card">
              <span>اعتبار قابل استفاده</span>
              <strong>{money(wallet.available_toman)}</strong>
              <p>
                قابل برداشت:{" "}
                <b>
                  {money(wallet.withdrawable_toman ?? wallet.available_toman)}
                </b>{" "}
                · فقط‌خرید: <b>{money(wallet.purchase_only_toman ?? "0")}</b>
              </p>
              <small>
                کل موجودی: {money(wallet.balance_toman)} · در انتظار بازپرداخت:{" "}
                {money(wallet.held_toman)}
              </small>
              <div className="buy-row">
                <a className="buy-secondary" href="/wallet?view=transactions">مشاهده تراکنش‌ها</a>
                <button
                  onClick={() => setTopup(true)}
                  disabled={!onlineMethods.length || purchaseAccess?.allowed === false}
                >
                  شارژ کیف پول
                </button>
                {wallet.funding_methods.length > 0 && <button className="buy-secondary" onClick={() => setManualDeposit(true)} disabled={purchaseAccess?.allowed === false}>ثبت رسید واریز</button>}
                <button onClick={() => setRefund(true)}>
                  درخواست بازپرداخت
                </button>
              </div>
            </div>
            <section className="buy-panel">
              <h2>گردش کیف پول</h2>
              {!!wallet.credits?.length && (
                <section
                  className="buy-credit-lots"
                  aria-label="منابع اعتبار کیف پول"
                >
                  <h2>اعتبارهای کیف پول</h2>
                  {[...wallet.credits].reverse().map((l) => (
                    <article key={l.id}>
                      <div>
                        <b>{l.title}</b>
                        <span className="buy-credit-kind">
                          {l.withdrawable ? "قابل برداشت" : "فقط قابل خرید"}
                        </span>
                      </div>
                      <p>{l.description}</p>
                      <p>
                        مانده آزاد: <b>{money(l.free_toman)}</b> · رزروشده:{" "}
                        {money(l.held_toman)}
                      </p>
                      <small>
                        {new Date(l.at).toLocaleDateString("fa-IR")}
                      </small>
                    </article>
                  ))}
                </section>
              )}
              {wallet.entries.length ? (
                wallet.entries
                  .slice()
                  .reverse()
                  .map((e) => (
                    <div key={e.id} className="buy-total">
                      <span>
                        {label(e.kind)}
                        <small>{new Date(e.at).toLocaleString("fa-IR")}</small>
                      </span>
                      <b>{money(e.amount_toman)}</b>
                    </div>
                  ))
              ) : (
                <p>تراکنشی ثبت نشده است.</p>
              )}
            </section>
            <section className="buy-panel">
              <h2>اعلام واریزها</h2>
              <Deposits rows={wallet.deposits} token={token} onRefresh={load} />
            </section>
            <section className="buy-panel">
              <h2>درخواست‌های بازپرداخت</h2>
              {wallet.refunds.length ? (
                wallet.refunds.map((r) => (
                  <div key={r.id}>
                    <b>
                      {money(r.amount_toman)} · {label(r.status)}
                    </b>
                    <p>{r.instructions}</p>
                    <p>
                      {r.reason} {r.reference && " · مرجع " + r.reference}
                    </p>
                  </div>
                ))
              ) : (
                <p>درخواستی ثبت نشده است.</p>
              )}
            </section>
            {topup && purchaseAccess?.allowed !== false && (
              <Modal title="شارژ آنلاین کیف پول" onClose={() => setTopup(false)}>
                <OnlineWalletTopup methods={onlineMethods} token={token} onRefresh={load} />
              </Modal>
            )}
            {manualDeposit && purchaseAccess?.allowed !== false && (
              <Modal title="ثبت رسید واریز" onClose={() => setManualDeposit(false)}>
                <DepositForm
                  methods={wallet.funding_methods}
                  destination={wallet.destination}
                  onDone={async () => {
                    setManualDeposit(false);
                    await load();
                  }}
                />
              </Modal>
            )}
            {refund && (
              <Modal
                busy={action.busy}
                title="درخواست بازپرداخت دستی"
                onClose={() => setRefund(false)}
              >
                <form
                  onSubmit={(e) => {
                    const v = values(e),
                      input = {
                        amount_toman: digits(v.amount),
                        instructions: v.instructions,
                      };
                    void action.run(async (key) => {
                      await call(
                        "/storefront/wallet/refunds",
                        token,
                        input,
                        undefined,
                        key,
                      );
                      setRefund(false);
                      await load();
                    }, JSON.stringify(input));
                  }}
                >
                  <Input
                    name="amount"
                    label="مبلغ بازپرداخت (تومان)"
                    inputMode="decimal"
                    required
                  />
                  <label className="buy-field">
                    اطلاعات مقصد و توضیح درخواست
                    <textarea name="instructions" maxLength={2000} required />
                  </label>
                  <p>
                    مبلغ تا رسیدگی تیم از اعتبار قابل استفاده کنار گذاشته
                    می‌شود. پرداخت بانکی به‌صورت دستی انجام خواهد شد.
                  </p>
                  <Feedback action={action} />
                  <button className="buy-primary" disabled={action.busy}>
                    ثبت درخواست رسیدگی
                  </button>
                </form>
              </Modal>
            )}
          </>
        )}
      </>
    </BusyRegion>
  );
}
export function AccountPage({ addresses = false }: { addresses?: boolean }) {
  const { token, profile, refreshProfile } = useCommerce(),
    action = useAction();
  return (
    <CommerceShell title={addresses ? "آدرس‌های من" : "حساب کاربری"}>
      <BusyRegion busy={action.busy}>
        <RequireLogin>
          {addresses ? (
            <AddressBook />
          ) : (
            <>
              <nav className="buy-account-nav">
                <a href="/account/wishlist">علاقه‌مندی‌ها</a>
                <a href="/account/recently-viewed">بازدیدهای اخیر</a>
                <a href="/account/orders">سفارش‌ها</a>
                <a href="/account/support">پیام‌های پشتیبانی</a>
                <a href="/account/addresses">آدرس‌ها</a>
                <a href="/wallet">کیف پول</a>
                <a href="/wallet?view=transactions">تراکنش‌های کیف پول</a>
              </nav>
              <div className="buy-profile-grid">
                <section className="buy-panel buy-profile-contact">
                  <h2>اطلاعات حساب</h2>
                  <p>
                    ایمیل اختیاری است و برای ورود با رمز استفاده می‌شود؛ ورود با
                    OTP از طریق موبایل است.
                  </p>
                  <form
                    key={profile?.name + ":" + profile?.email}
                    onSubmit={(e) => {
                      const v = values(e);
                      void action.run(async () => {
                        await call(
                          "/storefront/account/profile",
                          token,
                          {
                            name: v.name,
                            email: v.email,
                            ...(v.current_password ? { current_password: v.current_password } : {}),
                            ...(v.national_id
                              ? { national_id: v.national_id }
                              : {}),
                          },
                          "PATCH",
                        );
                        await refreshProfile();
                        action.setNotice("اطلاعات حساب ذخیره شد.");
                      });
                    }}
                  >
                    <Input
                      name="name"
                      label="نام"
                      defaultValue={profile?.name}
                      required
                    />
                    <Input
                      name="national_id"
                      label="کد ملی (برای تحویل سفارش به خودتان الزامی)"
                      defaultValue={profile?.national_id ?? ""}
                      maxLength={10}
                      inputMode="numeric"
                      dir="ltr"
                    />
                    <Input
                      name="email"
                      label="ایمیل (اختیاری)"
                      type="email"
                      defaultValue={profile?.email ?? ""}
                    />
                    {profile?.password_available && <Input
                      name="current_password"
                      label="رمز عبور فعلی برای تغییر اطلاعات حساس"
                      type="password"
                      autoComplete="current-password"
                    />}
                    <Feedback action={action} />
                    <button className="buy-primary" disabled={action.busy}>
                      ذخیره پروفایل
                    </button>
                  </form>
                </section>
                {profile && <PasswordSettings hasPassword={profile.password_available} savePassword={async (password, currentPassword) => {
                  await call("/storefront/account/profile", token, { password, ...(currentPassword ? { current_password: currentPassword } : {}) }, "PATCH");
                  void refreshProfile().catch(() => {});
                }} />}
              </div>
            </>
          )}
        </RequireLogin>
      </BusyRegion>
    </CommerceShell>
  );
}
export function BusinessPage({ slug }: { slug: string }) {
  const site = useVitrine();
  const { data: business, loading, error, refresh } = usePublicBusiness();
  const entry = businessPages.find(([key]) => key === slug);
  const text = entry && business?.[entry[1]];
  const summary = slug === "shipping" ? business?.shipping_summary : slug === "returns" ? business?.return_summary : undefined;
  const bale = business?.social_links?.find((link) => link.kind === "bale");
  return (
    <CommerceShell title={vitrineBrand(entry?.[2] ?? "صفحه پیدا نشد", site)}>
      <section className="buy-panel buy-prose business-public-page">
        {loading && !business ? <p role="status">در حال دریافت اطلاعات صفحه…</p> :
          error ? <div role="alert"><p>{error}</p><button onClick={refresh}>تلاش مجدد</button></div> :
          text ? <>
            {summary && <p className="buy-note">{summary}</p>}
            <div className="business-page-body">{text}</div>
            {slug === "contact" && (
              <nav className="business-contact-actions" aria-label={"راه‌های ارتباط با " + site.name}>
                <a className="buy-link" href="/account/support">ثبت تیکت پشتیبانی</a>
                {bale && <a className="buy-link" href={bale.url} target="_blank" rel="noopener noreferrer">
                  <SocialIcon kind="bale" /> پیام در بله
                </a>}
              </nav>
            )}
          </> : <><p>این صفحه در دسترس نیست.</p><a href="/">بازگشت به صفحه اصلی</a></>}
      </section>
    </CommerceShell>
  );
}
