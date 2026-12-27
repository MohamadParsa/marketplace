import { AccountBalanceWalletOutlined, ArticleOutlined, AssignmentOutlined, BusinessOutlined, ContactsOutlined, DoneAllOutlined, FlagOutlined, LocalShippingOutlined, MapOutlined, ScheduleOutlined, SettingsInputAntennaOutlined, LocationCityOutlined, HelpOutline, SearchOutlined } from "@mui/icons-material";
import { GuidedFormTitle, PageGuide } from "../../shared/section-help";
import { PurchasePolicyPanel } from "./purchase-policy-panel";
import { AddressMapSettingsPanel } from "./address-map-settings-panel";
import { IntegrationSettingsPanel } from "./integration-settings-panel";
import { TorobFeedSettingsPanel } from "./torob-feed-settings-panel";
import { SMSSettingsPanel } from "./sms-settings-panel";
import { SMSTemplatesPanel } from "./sms-templates-panel";
import { EditorTabs } from "../../shared/editor-tabs";
import { PaymentGatewaySettings } from "./payment-gateway-settings";
import { PaymentLogoField } from "./payment-logo-field";
import { normalizeTransferReference, transferReferenceError } from "../../../../../packages/commerce-client/transfer-reference";
import { PersianDateField, PersianDatesField } from "../../../../../packages/date-controls/persian-date-field";
import { tehranCapacityDate, persianCapacityDate, persianDigits, validISODate } from "../../../../../packages/date-controls/calendar";
import { PurchaseRequests, PurchaseHistory } from "../operations/order-requests-panel";
import { ReturnFinancePanel } from "./return-finance-panel";
import { OrderOperationsPanel, orderActionLabels } from "../operations/order-operations-panel";
import { SellerOrderPrintButtons } from "../operations/order-print-button";
import { ChoiceField, MultiChoiceField } from "../../shared/option-select";
import {
  deliveryPromise,
  shippingCharge,
} from "../../../../../packages/commerce-client/shipping-presentation";
import { sellerOrderStatusMenu, sellerOrderMatches, useSellerOrderList } from "../operations/order-status-menu";
import { SupplyOverduePanel } from "../operations/supply-overdue-panel";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import {
  BusinessContentEditor,
  businessDraft,
} from "./business-content-editor";
import { GeographyEditor } from "./geography-editor";
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  Alert,
  Button,
  Checkbox,
  Switch,
  Dialog,
  DialogContent,
  DialogActions,
  FormControlLabel,
  MenuItem,
  Tab,
  Tabs,
  TextField,
} from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import { dateTime } from "../../shared/format";
import { WorkNavigation, WorkQueue, WorkQueueRow, WorkTopics } from "../../shared/workspace-layout";
import { PaginationControls, usePagedRows } from "../../shared/pagination";
import { DataTable, PageHeader, Status, WorkMetrics } from "../../shared/components";
import type {
  AdminView,
  Deposit,
  Purchase,
  PaymentAttempt,
  Settings,
  Method,
  Refund,
} from "../../../../../packages/commerce-client/types";
import { label, money } from "../../../../../packages/commerce-client/types";
const base = import.meta.env.VITE_API_BASE_URL ?? "";
async function request<T>(
  path: string,
  token: string,
  body?: unknown,
  key?: string,
  method?: string,
): Promise<T> {
  const r = await fetch(base + path, {
    method: method ?? (body ? "POST" : "GET"),
    cache: "no-store",
    headers: {
      Authorization: "Bearer " + token,
      "Content-Type": "application/json",
      ...(body ? { "Idempotency-Key": key ?? crypto.randomUUID() } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!r.ok) {
    const e = await r.json().catch(() => ({}));
    if (e.code === "sales_restricted")
      throw Error(e.message ?? "امکان خرید برای این مشتری موقتاً محدود است.");
    const fieldMessages:Record<string,string>={
      invalid_transfer_reference:"کد پیگیری روی رسید بانک معتبر نیست؛ ۳ تا ۸۰ نویسه شامل عدد، حروف لاتین یا خط تیره وارد کنید.",
      invalid_transfer_date:"تاریخ واقعی انتقال را وارد کنید؛ تاریخ آینده معتبر نیست.",
      refund_reason_required:"شرح ثبت نتیجه انتقال بانکی را وارد کنید.",
    };
    throw Error(
      fieldMessages[e.code] ??
      (
        {
          401: "نشست منقضی شده است؛ دوباره وارد شوید.",
          403: "مجوز این عملیات را ندارید.",
          409:
            e.code === "insufficient_wallet"
              ? "اعتبار قابل استفاده مشتری کافی نیست."
              : "اطلاعات تغییر کرده یا عملیات قبلاً انجام شده؛ وضعیت را تازه کنید.",
          400: "اطلاعات یا محدودیت‌های روش پرداخت معتبر نیست.",
        } as Record<number, string>
      )[r.status] ?? "دریافت یا ثبت انجام نشد؛ دوباره تلاش کنید.",
    );
  }
  return r.json();
}
function OrderPaymentFlow({purchase, token}: {purchase: Purchase; token: string}) {
  type Flow = {placed_at: string; start_failures: {at: string; stage: string; code: string; request_id?: string}[]};
  const [flow, setFlow] = useState<Flow | null>(null);
  const [loadError, setLoadError] = useState(false);
  const [loading, setLoading] = useState(false);
  const stages: Record<string, string> = {"check-previous":"بررسی پرداخت قبلی","save-attempt":"ذخیرهٔ تلاش پرداخت پیش از تماس با درگاه","open-gateway":"آماده‌سازی درگاه","claim-request":"آماده‌سازی درخواست درگاه","save-gateway-response":"ثبت پاسخ درگاه"};
  async function load() {
    setLoading(true);
    setLoadError(false);
    try { setFlow(await request<Flow>("/backoffice/commerce/orders/" + encodeURIComponent(purchase.id) + "/payment-flow", token)); }
    catch { setLoadError(true); }
    finally { setLoading(false); }
  }
  const time = (at: string) => new Date(at).toLocaleString("fa-IR");
  return <details className="commerce-order-box" onToggle={event => {
    if (event.currentTarget.open && !loading) void load();
  }}>
    <summary>گزارش مراحل پرداخت</summary>
    {loading && <p role="status">در حال دریافت گزارش…</p>}
    {loadError && <p role="alert">گزارش پرداخت دریافت نشد. برای تلاش دوباره این بخش را ببندید و باز کنید.</p>}
    {flow && <ul>
      <li><time dateTime={flow.placed_at}>{time(flow.placed_at)}</time>{" · "}سفارش ثبت شد</li>
      {(flow.start_failures ?? []).map((failure, index) => <li key={failure.request_id || failure.at + ":" + index}>
        <time dateTime={failure.at}>{time(failure.at)}</time>{" · "}{stages[failure.stage] ?? failure.stage}{" · "}ناموفق
        {" · "}<bdi dir="ltr">{failure.code}</bdi>
        {failure.request_id && <>{" · شناسه پیگیری "}<bdi dir="ltr">{failure.request_id}</bdi></>}
      </li>)}
      {!flow.start_failures?.length && <li>برای این سفارش خطای داخلیِ ثبت‌شده‌ای در شروع پرداخت وجود ندارد.</li>}
    </ul>}
    <p>درخواست، پاسخ و تأیید خود درگاه در جزئیات هر تلاش پرداخت نمایش داده می‌شود.</p>
  </details>;
}

function GatewayAttemptHistory({ purchase, attempt, token }: {purchase: Purchase; attempt: PaymentAttempt; token: string}) {
  type Trace = {at: string; stage: string; curl: string; response?: string; http_status?: number; message?: string; customer_message?: string};
  const [dialog, setDialog] = useState<{rows?: Trace[]; error?: string} | null>(null);
  const [copyStatus, setCopyStatus] = useState("");
  const gateway = attempt.gateway;
  if (!gateway) return null;
  const show = async () => {
    setDialog({});
    setCopyStatus("");
    try {
      const rows = await request<Trace[]>("/backoffice/commerce/orders/" + encodeURIComponent(purchase.id) + "/gateway-attempts/" + encodeURIComponent(attempt.id), token);
      setDialog(current => current ? {rows} : current);
    } catch (error) {
      setDialog(current => current ? {error: (error as Error).message} : current);
    }
  };
  const labels: Record<string, string> = { oauth: "احراز هویت API", request: "درخواست پرداخت", redirect: "هدایت به درگاه", callback: "بازگشت از درگاه", verify: "تأیید پرداخت", inquiry: "استعلام پرداخت" };
  const fields = [
    ["شناسه پرداخت", attempt.id],
    ["زمان ثبت", new Date(attempt.created_at).toLocaleString("fa-IR")],
    ["درگاه", gateway.provider_name + " · " + attempt.method_name],
    ["شماره سفارش", gateway.order_number],
    [gateway.provider === "carbon" ? "مرجع فاکتور کربن" : "توکن درخواست", gateway.request_token],
    ...(gateway.provider === "carbon" ? [] : [["توکن پاسخ", gateway.response_token]]),
    [gateway.provider === "carbon" ? "شناسه پیگیری چریوا" : "شماره مرجع", gateway.reference],
    ["پیام درگاه", gateway.message],
    ["علت بسته‌شدن تلاش", gateway.closed_reason],
    ["خطای تلاش", attempt.failure_code],
  ];
  const showResponse = (raw?: string) => {
    if (!raw) return "";
    try { return JSON.stringify(JSON.parse(raw), null, 2); } catch { return raw; }
  };
  const copy = async () => {
    if (!dialog?.rows?.length) return;
    const metadata = fields.map(([name, value]) => name + " " + (value || "—")).join("\n");
    const calls = dialog.rows.map(row => [labels[row.stage] ?? row.stage, row.http_status && ("HTTP " + row.http_status), row.message, row.customer_message, row.curl, showResponse(row.response)].filter(Boolean).join("\n"));
    try {
      await navigator.clipboard.writeText([metadata, ...calls].join("\n\n"));
      setCopyStatus("جزئیات کپی شد.");
    } catch {
      setCopyStatus("کپی انجام نشد. متن را از همین پنجره انتخاب کنید.");
    }
  };
  return <>
    <dl className="work-record-facts">{fields.map(([name, value]) => <div key={name}>
      <dt>{name}</dt><dd><bdi>{value || "—"}</bdi></dd>
    </div>)}</dl>
    <Button size="small" variant="outlined" onClick={() => void show()}>درخواست‌ها و پاسخ‌های درگاه</Button>
    <Dialog open={dialog !== null} onClose={() => setDialog(null)} fullWidth maxWidth="md">
      <GuidedFormTitle section="gateway-log">جزئیات ارتباط با {gateway.provider_name}</GuidedFormTitle>
      <DialogContent dividers>
        {dialog?.error && <Alert severity="error">{dialog.error}</Alert>}
        {!dialog?.error && !dialog?.rows && <p role="status">دریافت اطلاعات…</p>}
        {dialog?.rows?.length === 0 && <p>هنوز فراخوانی ثبت نشده است.</p>}
        {dialog?.rows?.map((row, i) => <section className="gateway-call" key={row.at + row.stage + i}>
          <header>
            <h3>{labels[row.stage] ?? row.stage}</h3>
            <time dateTime={row.at}>{new Date(row.at).toLocaleString("fa-IR")}</time>
            {!!row.http_status && <span className="work-status-badge" dir="ltr">HTTP {row.http_status}</span>}
          </header>
          {row.message && <p><strong>پیام درگاه:</strong> {row.message}</p>}
          {row.customer_message && row.customer_message !== row.message && <Alert severity="warning">{row.customer_message}</Alert>}
          <div className="gateway-call-payload">
            <section><h4>درخواست (cURL)</h4>
              {row.curl ? <pre dir="ltr">{row.curl}</pre> : <p>متن درخواست ثبت نشده است.</p>}
            </section>
            <section><h4>پاسخ درگاه</h4>
              {row.response ? <pre dir="ltr">{showResponse(row.response)}</pre> : <p>{row.stage === "redirect" ? "ادامه در مرورگر مشتری انجام می‌شود." : "پاسخ قابل خواندن ثبت نشد."}</p>}
            </section>
          </div>
        </section>)}
      </DialogContent>
      <DialogActions>
        <span role="status">{copyStatus}</span>
        <Button onClick={() => void copy()} disabled={!dialog?.rows?.length}>کپی جزئیات</Button>
        <Button onClick={() => setDialog(null)}>بستن</Button>
      </DialogActions>
    </Dialog>
  </>;
}

function Receipt({ id, token }: { id: string; token: string }) {
  const [url, setURL] = useState(""),
    [error, setError] = useState("");
  useEffect(() => {
    let active = true,
      object = "";
    fetch(base + "/backoffice/commerce/receipts/" + id, {
      headers: { Authorization: "Bearer " + token },
      cache: "no-store",
    })
      .then(async (r) => {
        if (!r.ok) throw Error("دریافت رسید مجاز نیست یا انجام نشد.");
        const b = await r.blob();
        if (active) {
          object = URL.createObjectURL(b);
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
  }, [id, token]);
  return error ? (
    <Alert severity="error">{error}</Alert>
  ) : url ? (
    <a target="_blank" href={url} rel="noreferrer">
      <img src={url} className="commerce-receipt" alt="تصویر رسید خصوصی" />
    </a>
  ) : (
    <p>دریافت رسید…</p>
  );
}
function States({ p }: { p: Purchase }) {
  return (
    <>
      <div className="commerce-status">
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
        <p>پیگیری: {label(p.status)}</p>}
      {!!p.events?.length && <details>
        <summary>تاریخچه سفارش و پرداخت</summary>
        <ol>
          {p.events.map((e, i) => (
            <li key={i}>
              {label(e.action)} · {new Date(e.at).toLocaleString("fa-IR")}
              <small>
                سفارش: {label(e.order_status)} · پرداخت:{" "}
                {label(e.payment_status)}
              </small>
            </li>
          ))}
        </ol>
      </details>}
    </>
  );
}
export function CommercePage({
  token,
  settingsOnly = false,
  financialOnly = false,
  embedded = false,
}: {
  token: string;
  settingsOnly?: boolean;
  financialOnly?: boolean;
  embedded?: boolean;
}) {
  const { state } = useWorkspace(),
    [data, setData] = useState<AdminView | null>(null),
    [settings, setSettings] = useState<Settings | null>(null),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [tab, setTab] = useState(financialOnly ? 1 : 0),
    [selected, setSelected] = useState<{
      kind: "deposit" | "purchase" | "refund";
      id: string;
    } | null>(null);
  const [settingsParams, setSettingsParams] = useSearchParams();
  const requestedSettingsTab = settingsParams.get("tab");
  const settingsTab = settingsTopics.find(([id]) => id === requestedSettingsTab)?.[0];
  const setSettingsTab = (next: string) => {
    const params = new URLSearchParams(settingsParams);
    params.set("tab", next);
    params.delete("help");
    setSettingsParams(params);
  };
  const running = useRef(false),
    keys = useRef(new Map<string, string>());
  const load = useCallback(async () => {
    setSettings(null);
    const v = await request<AdminView>("/backoffice/commerce", token);
    setData(v);
    if (!financialOnly && v.permissions["commerce.settings.read"]) {
      const next = await request<Settings>(
        "/backoffice/commerce/settings",
        token,
      );
      const timing = next.shipping_timing;
      if (
        !timing ||
        typeof timing.ready_time !== "string" ||
        typeof timing.cutoff_time !== "string" ||
        !Number.isInteger(timing.min_slot_lead_minutes) ||
        typeof timing.allow_same_day_slots !== "boolean"
      ) {
        throw Error(
          "تنظیمات زمان‌بندی از سرور دریافت نشد. نسخهٔ رابط و سرویس باید هماهنگ شوند؛ پس از به‌روزرسانی سرویس، به‌روزرسانی فهرست را بزنید.",
        );
      }
      setSettings(next);
    }
  }, [token, financialOnly]);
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
      key = crypto.randomUUID();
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
  useEffect(() => {
    void run(async () => {
      await load();
    });
  }, [load]);
  const mutation = async (path: string, input: unknown, key: string) => {
    await request(
      "/backoffice/commerce/" + path,
      token,
      input,
      key,
      path === "settings" ? "PATCH" : undefined,
    );
    await load();
    setSelected(null);
    setNotice("عملیات ثبت شد؛ وضعیت جدید را بررسی کنید.");
  };
  const selectedDeposit = data?.deposits.find(
      (d) => selected?.kind === "deposit" && d.id === selected.id,
    ),
    selectedPurchase = data?.purchases.find(
      (p) => selected?.kind === "purchase" && p.id === selected.id,
    ),
    selectedRefund = data?.refunds.find(
      (r) => selected?.kind === "refund" && r.id === selected.id,
    );
  return (
    <>
      {!embedded && (!settingsOnly || settingsTab) && <PageHeader title={settingsOnly
        ? settingsTopics.find(([id]) => id === settingsTab)?.[1] ?? "تنظیمات و اتصال‌ها"
        : financialOnly ? "مالی و کیف پول" : "سفارش‌ها و پرداخت‌های سایت"}
        description={settingsOnly
          ? settingsTopics.find(([id]) => id === settingsTab)?.[2] ?? "موضوع تنظیمات را انتخاب کنید."
          : financialOnly ? "رسید، برداشت و بازپرداخت را با مبلغ، وضعیت و اقدام بعدی پیگیری کنید." : "تأیید واریز و تأیید پرداخت سفارش"}
        areaNavigation={!settingsOnly && !financialOnly}
        action={settingsOnly && settingsTab ? <Button component={Link} to="/commerce-settings" variant="outlined">همهٔ تنظیمات</Button> : financialOnly ? <Button component={Link} to="/finance" variant="outlined">مرکز عملیات مالی</Button> : undefined}/>}
      {error && <Alert severity="error">{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {settingsOnly && !settingsTab ? <SettingsDirectory /> : !data ? (
        <section className="panel">
          <p role="status">
            {error ? "اطلاعات در دسترس نیست." : "در حال دریافت…"}
          </p>
        </section>
      ) : settingsOnly ? (
        settings && settingsTab ? (
          <>
            <SettingsForm
              token={token}
              key={settings.version}
              settings={settings}
              activeTab={settingsTab}
              onTabChange={setSettingsTab}
              permissions={data.permissions}
              categories={state.categories ?? []}
              stores={state.stores ?? []}
              busy={busy}
              saveError={error}
              save={(body) =>
                run(async (key) => {
                  await mutation("settings", body, key);
                }, JSON.stringify(body))
              }
            />
          </>
        ) : !data.permissions["commerce.settings.read"] ? (
          <Alert severity="warning">دسترسی مشاهده تنظیمات ندارید.</Alert>
        ) : !error ? (
          <p role="status">در حال دریافت تنظیمات…</p>
        ) : null
      ) : financialOnly ? (
        <WalletConsole data={data} token={token} refreshing={busy} refresh={() => run(load)}
          open={row => setSelected({kind:row.kind,id:row.item.id})}/>
      ) : (
        <>
          <Tabs
            value={tab}
            onChange={(_, v: number) => setTab(v)}
            variant="scrollable"
          >
            {!financialOnly && <Tab value={0} label={"سفارش‌ها (" + data.purchases.length + ")"} />}
            <Tab value={1} label={"اعلام واریز (" + data.deposits.length + ")"} />
            <Tab value={2} label={"بازپرداخت (" + data.refunds.length + ")"} />
            {data.permissions["commerce.refunds.resolve"] && <Tab value={3} label="تعدیلات مرجوعی اقلام" />}
          </Tabs>
          {tab === 3 ? <ReturnFinancePanel token={token} /> : <section className="panel commerce-list">
            {tab === 0 ? (
              <DataTable
                key="purchases"
                rows={data.purchases.slice().reverse()}
                columns={[
                  { title: "شماره سفارش", render: (p) => `#${p.number}` },
                  {
                    title: "مشتری",
                    render: (p) =>
                      `${p.customer_name || "مشتری"} · ${p.customer_phone || ""}`,
                  },
                  { title: "مبلغ", render: (p) => money(p.quote.total_toman) },
                  {
                    title: "وضعیت سفارش",
                    render: (p) => label(p.order_status),
                  },
                  {
                    title: "وضعیت پرداخت",
                    render: (p) => label(p.payment_status),
                  },
                  {
                    title: "درخواست لغو",
                    render: (p) =>
                      p.cancellation_requested ? "در انتظار رسیدگی" : "ندارد",
                  },
                  {
                    title: "عملیات",
                    render: (p) => (
                      <Button
                        onClick={() =>
                          setSelected({ kind: "purchase", id: p.id })
                        }
                      >
                        جزئیات سفارش
                      </Button>
                    ),
                  },
                ]}
              />
            ) : tab === 1 ? (
              <DataTable
                key="deposits"
                rows={data.deposits.slice().reverse()}
                columns={[
                  {
                    title: "مشتری",
                    render: (d) =>
                      `${d.customer_name || "مشتری"} · ${d.customer_phone || ""}`,
                  },
                  { title: "روش", render: (d) => d.method_name },
                  { title: "تاریخ", render: (d) => persianDigits(persianCapacityDate(d.date)) },
                  { title: "مرجع", render: (d) => d.reference },
                  { title: "مبلغ", render: (d) => money(d.amount_toman) },
                  {
                    title: "نوع شارژ",
                    render: (d) =>
                      d.purchase_id ? "مرتبط با سفارش" : "شارژ مستقل کیف پول",
                  },
                  { title: "وضعیت", render: (d) => label(d.status) },
                  {
                    title: "عملیات",
                    render: (d) => (
                      <Button
                        onClick={() =>
                          setSelected({ kind: "deposit", id: d.id })
                        }
                      >
                        مشاهده و بررسی واریز
                      </Button>
                    ),
                  },
                ]}
              />
            ) : (
              <DataTable
                key="refunds"
                rows={data.refunds.slice().reverse()}
                columns={[
                  { title: "مشتری", render: (r) => r.customer_name || "مشتری" },
                  { title: "مبلغ", render: (r) => money(r.amount_toman) },
                  { title: "وضعیت", render: (r) => label(r.status) },
                  {
                    title: "عملیات",
                    render: (r) => (
                      <Button
                        onClick={() =>
                          setSelected({ kind: "refund", id: r.id })
                        }
                      >
                        رسیدگی بازپرداخت
                      </Button>
                    ),
                  },
                ]}
              />
            )}
          </section>}
          <details className="panel commerce-audit">
            <summary>تاریخچه عملیات مالی</summary>
            <p>سابقه ثبت و بررسی عملیات در محدوده دسترسی شما؛ این بخش برای پیگیری است و اقدامی برای تکمیل پرداخت ندارد.</p>
            {data.audit
              .slice(-30)
              .reverse()
              .map((a, i) => (
                <p key={a.id ?? i}>
                  {({"commerce.deposit.review":"بررسی اعلام واریز","commerce.refund.resolve":"ثبت نتیجه برداشت بانکی","commerce.refund.request":"ثبت درخواست برداشت","commerce.purchase.confirm":"ثبت پرداخت سفارش","commerce.purchase.accept":"ثبت سفارش","commerce.purchase.admin-cancel":"لغو سفارش"} as Record<string,string>)[a.action] ?? "ثبت عملیات مالی"} · {data.purchases.find(p => p.id === a.target)?.number ?? data.deposits.find(d => d.id === a.target)?.customer_name ?? data.refunds.find(r => r.id === a.target)?.customer_name ?? "سابقه ثبت‌شده"}
                </p>
              ))}
          </details>
        </>
      )}
      <Dialog
        open={!!selected}
        onClose={() => {
          if (!busy) setSelected(null);
        }}
        fullWidth
        maxWidth={selectedPurchase?"xl":selectedRefund?"sm":"md"}
      >
        <GuidedFormTitle section={financialOnly ? selectedDeposit ? "wallet-deposit-review" : selectedPurchase ? "wallet-review" : "wallet-transfer-review" : "orders"}>
          {selectedDeposit
            ? "بررسی اعلام واریز"
            : selectedPurchase
              ? "جزئیات سفارش"
              : "ثبت نتیجه انتقال بانکی"}
        </GuidedFormTitle>
        <DialogContent>
          {error && <Alert severity="error">{error}</Alert>}
          {selectedDeposit && (
            <DepositReview
              key={selectedDeposit.id}
              deposit={selectedDeposit}
              token={token}
              busy={busy}
              allowed={!!data?.permissions["commerce.deposits.review"]}
              submit={(input) =>
                void run(async (key) => {
                  await mutation("deposits/review", input, key);
                }, JSON.stringify(input))
              }
            />
          )}{" "}
          {selectedPurchase && <PurchaseRequests id={selectedPurchase.id} onChanged={load}/>}
          {selectedPurchase && <PurchaseHistory id={selectedPurchase.id} version={selectedPurchase.version}/>}
          {selectedPurchase && (
            <PurchaseReview
              key={selectedPurchase.id + ":" + selectedPurchase.version}
              purchase={selectedPurchase}
              token={token}
              canReadDeposits={!!data?.permissions["commerce.deposits.read"]}
              busy={busy}
              allowed={!!data?.permissions["commerce.orders.confirm"]}
              submit={(cancel, reason) =>
                void run(
                  async (key) => {
                    await mutation(
                      cancel ? "orders/cancel" : "orders/confirm",
                      {
                        id: selectedPurchase.id,
                        version: selectedPurchase.version,
                        reason,
                      },
                      key,
                    );
                  },
                  "order:" +
                    selectedPurchase.id +
                    selectedPurchase.version +
                    cancel +
                    reason,
                )
              }
            />
          )}{" "}
          {selectedRefund && (
            <RefundReview
              key={selectedRefund.id}
              refund={selectedRefund}
              busy={busy}
              allowed={!!data?.permissions["commerce.refunds.resolve"]}
              submit={(input) =>
                void run(async (key) => {
                  await mutation("refunds/resolve", input, key);
                }, JSON.stringify(input))
              }
            />
          )}
        </DialogContent>
        <DialogActions><Button disabled={busy} onClick={() => setSelected(null)}>
            بستن
          </Button></DialogActions>
      </Dialog>
    </>
  );
}
type WalletRow =
  | { kind: "deposit"; item: AdminView["deposits"][number] }
  | { kind: "refund"; item: AdminView["refunds"][number] };

function WalletConsole({ data, token, open, refresh, refreshing }: {
  data: AdminView;
  token: string;
  open: (row: WalletRow) => void;
  refresh: () => Promise<void>;
  refreshing: boolean;
}) {
  const [params,setParams] = useSearchParams();
  const [input,setInput] = useState(params.get("q") ?? "");
  const q = params.get("q") ?? "";
  const type = params.get("type") ?? "";
  const stage = params.get("status") ?? "";
  const tab = params.get("tab") === "adjustments" && data.permissions["commerce.refunds.resolve"]
    ? "adjustments" : params.get("tab") === "history" ? "history" : "queue";
  function change(part: Record<string,string>) {
    const next = new URLSearchParams(params);
    Object.entries(part).forEach(([key,value]) => value ? next.set(key,value) : next.delete(key));
    setParams(next);
  }
  useEffect(() => setInput(q),[q]);
  const pendingStatuses = ["pending","requested","awaiting-confirmation","bank-pending","pending-review"];
  const pending = (row: WalletRow) => pendingStatuses.includes(row.item.status);
  const rows: WalletRow[] = [
    ...data.deposits.map(item=>({kind:"deposit" as const,item})),
    ...data.refunds.map(item=>({kind:"refund" as const,item})),
  ].sort((a,b)=>b.item.created_at.localeCompare(a.item.created_at));
  const normalize = (value:string) => value.trim().toLocaleLowerCase().replace(/[۰-۹٠-٩]/g,d=>String(d.charCodeAt(0)-(d>="۰"?1776:1632)));
  const filtered = rows.filter(row => (!type || row.kind === type) &&
    (!stage || pending(row) === (stage === "pending")) &&
    (!q || normalize([row.item.customer_name,row.item.customer_phone,row.item.reference].filter(Boolean).join(" ")).includes(normalize(q))));
  const description = (row:WalletRow) => row.kind === "refund" ? "برداشت یا بازپرداخت بانکی"
    : row.item.purchase_id ? "واریز مرتبط با سفارش" : "واریز به کیف پول";
  const action = (row:WalletRow) => <Button variant="outlined" size="small" onClick={()=>open(row)}>
    {pending(row) ? row.kind === "deposit" ? "تطبیق واریز" : "رسیدگی انتقال" : "مشاهدهٔ پرونده"}
  </Button>;
  const caption = (row:WalletRow) => <><b>{row.item.customer_name || "مشتری"}</b>
    <small>{row.item.reference ? "مرجع "+row.item.reference : "بدون مرجع ثبت‌شده"}</small></>;
  const queue = (kind:string, status:string) => change({type:kind,status,tab:""});
  return <>
    <WorkMetrics label="خلاصهٔ عملیات کیف پول" items={[
      {title:"واریز در انتظار بررسی",value:rows.filter(row=>row.kind==="deposit"&&pending(row)).length.toLocaleString("fa-IR"),icon:<AccountBalanceWalletOutlined/>,active:type==="deposit"&&stage==="pending",onClick:()=>queue("deposit","pending")},
      {title:"برداشت یا بازپرداخت در صف",value:rows.filter(row=>row.kind==="refund"&&pending(row)).length.toLocaleString("fa-IR"),icon:<ScheduleOutlined/>,active:type==="refund"&&stage==="pending",onClick:()=>queue("refund","pending")},
      {title:"تراکنش‌های رسیدگی‌شده",value:rows.filter(row=>!pending(row)).length.toLocaleString("fa-IR"),icon:<DoneAllOutlined/>,active:stage==="closed",onClick:()=>queue("","closed")},
    ]}/>
    <EditorTabs contained label="نماهای کیف پول" value={tab} onChange={value=>change({tab:value==="queue"?"":value})} panels={[
      {id:"queue",label:"صف عملیات",content:tab==="queue" && <DataTable compactToolbar
        rows={filtered.map(row=>({...row,id:row.kind+":"+row.item.id}))} searchable={false} loading={refreshing} refresh={refresh}
        empty={q||stage||type?"تراکنشی با این فیلترها پیدا نشد.":"هنوز عملیاتی برای کیف پول ثبت نشده است."}
        filters={<form className="work-filter-bar" onSubmit={event=>{event.preventDefault();change({q:input.trim()});}}>
          <TextField placeholder="نام، شماره موبایل یا مرجع پرداخت" inputProps={{"aria-label":"جست‌وجوی عملیات کیف پول"}} value={input} onChange={event=>setInput(event.target.value)}/>
          <Button type="submit" variant="outlined">جست‌وجو</Button>
          <ChoiceField compact label="نوع عملیات" clearLabel="همهٔ عملیات" value={type} options={[{id:"deposit",name:"واریز"},{id:"refund",name:"برداشت و بازپرداخت"}]} onChange={value=>change({type:value})}/>
          <ChoiceField compact label="وضعیت عملیات" clearLabel="همهٔ وضعیت‌ها" value={stage} options={[{id:"pending",name:"در انتظار رسیدگی"},{id:"closed",name:"رسیدگی شده"}]} onChange={value=>change({status:value})}/>
          {(q||stage||type) && <Button onClick={()=>change({q:"",type:"",status:""})}>پاک‌کردن</Button>}
        </form>}
        mobileRow={row=><><h3>{row.item.customer_name || "مشتری"}</h3><p>{description(row)} · {money(row.item.amount_toman)}</p><Status value={row.item.status} text={label(row.item.status)}/>{action(row)}</>}
        columns={[
          {title:"مرجع / مشتری",render:caption},
          {title:"نوع عملیات",render:description},
          {title:"مبلغ",render:row=>money(row.item.amount_toman)},
          {title:"وضعیت",render:row=><Status value={row.item.status} text={label(row.item.status)}/>},
          {title:"عملیات",render:action},
          {title:"روش واریز",exportOnly:true,render:row=>row.kind==="deposit"?row.item.method_name:"—"},
          {title:"تاریخ",exportOnly:true,render:row=>row.item.date?persianDigits(persianCapacityDate(row.item.date)):"—"},
        ]}
      />},
      ...(data.permissions["commerce.refunds.resolve"] ? [{id:"adjustments",label:"تعدیلات مرجوعی اقلام",content:tab==="adjustments" && <ReturnFinancePanel token={token}/>}]:[]),
      {id:"history",label:"تاریخچهٔ مالی",content:tab==="history" && <DataTable
        rows={data.audit.slice(-30).reverse()} searchable={false} showExport={false}
        empty="هنوز سابقه‌ای برای عملیات مالی ثبت نشده است."
        columns={[
          {title:"رخداد",render:row=>walletAuditTitles[row.action] ?? "ثبت عملیات مالی"},
          {title:"پرونده",render:row=>data.purchases.find(p=>p.id===row.target)?.number ?? data.deposits.find(d=>d.id===row.target)?.customer_name ?? data.refunds.find(r=>r.id===row.target)?.customer_name ?? "—"},
          {title:"زمان",render:row=>row.at && Number.isFinite(Date.parse(row.at)) ? dateTime(row.at) : "—"},
        ]}/>},
    ]}/>
  </>;
}

const walletAuditTitles: Record<string,string> = {
  "commerce.deposit.review":"بررسی اعلام واریز",
  "commerce.refund.resolve":"ثبت نتیجه برداشت بانکی",
  "commerce.refund.request":"ثبت درخواست برداشت",
  "commerce.purchase.confirm":"ثبت پرداخت سفارش",
  "commerce.purchase.accept":"ثبت سفارش",
  "commerce.purchase.admin-cancel":"لغو سفارش",
};

function Field({
  label: caption,
  value,
  onChange,
  ...props
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  type?: string;
  multiline?: boolean;
  required?: boolean;
  disabled?: boolean;
}) {
  return (
    <TextField
      label={caption}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      fullWidth
      margin="normal"
      size="small"
      {...props}
    />
  );
}
function DepositReview({
  deposit: d,
  token,
  busy,
  allowed,
  submit,
}: {
  deposit: Deposit;
  token: string;
  busy: boolean;
  allowed: boolean;
  submit: (input: unknown) => void;
}) {
  const [ref, setRef] = useState(""),
    [date, setDate] = useState(d.date),
    [amount, setAmount] = useState(""),
    [reason, setReason] = useState(""),
    [checked, setChecked] = useState(false);
  return (
    <div className="financial-review-layout">
      <aside className="work-record-overview" aria-label="خلاصهٔ اعلام واریز">
        <h3>اعلام واریز مشتری</h3>
        <dl className="work-record-facts">
          <div><dt>مبلغ اعلام‌شده</dt><dd>{money(d.amount_toman)}</dd></div>
          <div><dt>روش واریز</dt><dd>{d.method_name}</dd></div>
          <div><dt>مرجع اعلام‌شده</dt><dd><bdi>{d.reference}</bdi></dd></div>
          <div><dt>تاریخ واریز</dt><dd>{persianDigits(persianCapacityDate(d.date))}</dd></div>
          {d.destination.card_number && <div><dt>حساب مقصد</dt><dd><bdi>{d.destination.card_number}</bdi> · {d.destination.holder}</dd></div>}
        </dl>
        {d.receipt_id ? <Receipt id={d.receipt_id} token={token} /> : <p>تصویر رسید ارائه نشده است. سوابق بانکی را بررسی کنید.</p>}
      </aside>
      <section className="compact-editor-box financial-review-controls" aria-label="نتیجهٔ تطبیق واریز">
        <h3>نتیجهٔ تطبیق</h3>
        <Alert severity="info">تأیید واریز، کیف پول مشتری را شارژ می‌کند. رسیدگی به سفارش از پروندهٔ سفارش انجام می‌شود.</Alert>
      {d.status !== "pending" ? (
        <p>
          {label(d.status)} · {d.reason}
        </p>
      ) : allowed ? (
        <fieldset disabled={busy} className="refund-review-form">
          <Field
            label="مبلغ واقعی تطبیق‌شده (تومان)"
            value={amount}
            onChange={setAmount}
          />
          <Field label="مرجع واقعی تراکنش" value={ref} onChange={setRef} />
          <PersianDateField
            label="تاریخ واقعی واریز"
            required
            value={date}
            onChange={setDate}
          />
          <Field
            label="توضیح یا دلیل رد"
            value={reason}
            onChange={setReason}
            multiline
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={checked}
                onChange={(e) => setChecked(e.target.checked)}
              />
            }
            label="پرداخت واقعی را با سوابق بانکی / پرداخت حضوری تطبیق داده‌ام."
          />
          <div className="commerce-actions refund-review-wide">
            <Button
              variant="contained"
              disabled={!checked || !amount || !ref || busy || !validISODate(date)}
              onClick={() =>
                submit({
                  id: d.id,
                  version: d.version,
                  approve: true,
                  reason,
                  verified_amount_toman: amount,
                  verified_reference: ref,
                  verified_date: date,
                })
              }
            >
              تأیید و شارژ کیف پول
            </Button>
            <Button
              color="error"
              disabled={!reason.trim() || busy}
              onClick={() =>
                submit({ id: d.id, version: d.version, approve: false, reason })
              }
            >
              رد با دلیل
            </Button>
          </div>
        </fieldset>
      ) : (
        <Alert severity="warning">مجوز بررسی واریز ندارید.</Alert>
      )}
      </section>
    </div>
  );
}
export function PurchaseReview({
  purchase: p,
  mode = "all",
  token,
  canReadDeposits,
  busy,
  allowed,
  submit,
}: {
  purchase: Purchase;
  mode?: "all" | "payment";
  token: string;
  canReadDeposits: boolean;
  busy: boolean;
  allowed: boolean;
  submit: (cancel: boolean, reason: string) => void;
}) {
  const [reason, setReason] = useState(""),
    [checked, setChecked] = useState(false);
  const onlinePayment = p.quote.payment_method.kind === "online-gateway";
  return (
    <>
      <div className="commerce-order-heading">
        <div>
          <small>شماره سفارش</small>
          <h2>#{p.number}</h2>
        </div>
        <span>{new Date(p.created_at).toLocaleString("fa-IR")}</span>
      </div>
      <States p={p} />
      {onlinePayment && canReadDeposits && <OrderPaymentFlow key={p.id} purchase={p} token={token} />}
      {!!p.payment_attempts?.length && (
        <details className="commerce-order-box">
          <summary>سابقه تلاش‌های پرداخت ({p.payment_attempts.length.toLocaleString("fa-IR")})</summary>
          {p.payment_attempts.map((attempt,index) => <article key={attempt.id}>
            <div className="commerce-order-heading">
              <span>تلاش {(index+1).toLocaleString("fa-IR")} · {attempt.purpose === "wallet-funding" ? "تأمین وجه کیف پول" : "پرداخت سفارش"} · {attempt.method_name}</span>
              <span>{money(attempt.amount_toman)} · {label(attempt.status)}</span>
            </div>
            {attempt.gateway && <GatewayAttemptHistory purchase={p} attempt={attempt} token={token} />}
          </article>)}
          {!onlinePayment && <small>تأیید رسید واریز با تأیید پرداخت سفارش مرحلهٔ جداگانه‌ای دارد.</small>}
        </details>
      )}
      <div className="commerce-order-grid">
        <section
          className="commerce-order-box commerce-payment-box"
          aria-label="اطلاعات پرداخت"
        >
          <h3>اطلاعات پرداخت</h3>
          <dl>
            <div>
              <dt>روش انتخاب‌شده</dt>
              <dd>{p.quote.payment_method.name || "بدون نیاز به تأمین وجه"}</dd>
            </div>
            <div>
              <dt>جمع کالاها</dt>
              <dd>
                {money(p.quote.cash_subtotal_toman ?? p.quote.subtotal_toman)}
              </dd>
            </div>
            {Number(p.quote.markup_toman ?? "0") > 0 && (
              <div>
                <dt>مارکاپ {p.quote.sales_method?.name}</dt>
                <dd>{money(p.quote.markup_toman!)}</dd>
              </div>
            )}
            <div>
              <dt>هزینه ارسال</dt>
              <dd>{money(p.quote.shipping_toman)}</dd>
            </div>
            {Number(p.quote.packaging_toman) > 0 && <div><dt>هزینه بسته‌بندی و عملیات</dt><dd>{money(p.quote.packaging_toman!)}</dd></div>}
            {p.quote.contract_version === 2 && (
              <>
                <div>
                  <dt>کد / مبلغ تخفیف</dt>
                  <dd>
                    {p.quote.coupon_code || "بدون کد"} ·{" "}
                    {money(p.quote.discount_toman ?? "0")}
                  </dd>
                </div>
                <div>
                  <dt>اعتبار انتخابی کیف پول</dt>
                  <dd>{money(p.quote.wallet_selected_toman ?? "0")}</dd>
                </div>
                <div>
                  <dt>{onlinePayment ? "سهم درگاه" : "نیاز به تأمین وجه"}</dt>
                  <dd>{money(p.quote.funding_toman ?? "0")}</dd>
                </div>
              </>
            )}
            <div className="commerce-order-grand">
              <dt>مبلغ نهایی</dt>
              <dd>{money(p.quote.total_toman)}</dd>
            </div>
            {!onlinePayment && <>
            <div>
              <dt>اعتبار قابل استفاده</dt>
              <dd>
                {p.wallet_available_toman
                  ? money(p.wallet_available_toman)
                  : "—"}
              </dd>
            </div>
            <div>
              <dt>کسری اعتبار</dt>
              <dd>{p.shortfall_toman ? money(p.shortfall_toman) : "—"}</dd>
            </div>
            </>}
          </dl>
        </section>
        {p.discount_funding && (
          <section className="commerce-order-box" aria-label="سهم هزینه تخفیف">
            <h3>سهم هزینه تخفیف</h3>
            <p>نسخه قانون: {p.discount_funding.rule_version}</p>
            <p>
              چریوا: <b>{money(p.discount_funding.platform_toman)}</b>
            </p>
            <p>
              فروشنده: <b>{money(p.discount_funding.seller_toman)}</b>
            </p>
          </section>
        )}
        {!!p.credit_sources?.length && (
          <section
            className="commerce-order-box"
            aria-label="منابع اعتبار خرید"
          >
            <h3>منابع اعتبار خرید</h3>
            {p.credit_sources.map((a, i) => (
              <article key={i}>
                <b>
                  {a.kind === "selected-balance"
                    ? "اعتبار قبلی انتخابی"
                    : "وجه جدید تخصیص‌یافته"}
                </b>
                <p>
                  {money(a.amount_toman)} ·{" "}
                  {a.status === "held"
                    ? "رزرو"
                    : a.status === "posted"
                      ? "مصرف‌شده"
                      : "آزادشده"}
                </p>
                <p>
                  {a.title || "اعتبار کیف پول"} ·{" "}
                  {a.withdrawable ? "قابل برداشت" : "فقط قابل خرید"}
                </p>
              </article>
            ))}
          </section>
        )}
        {mode === "all" && <><section className="commerce-order-box" aria-label="گیرنده و آدرس">
          <h3>گیرنده و آدرس</h3>
          <b>{p.quote.address.recipient}</b>
          <p dir="ltr" className="commerce-phone">
            {p.quote.address.phone}
          </p>
          <p>
            {p.quote.address.province}، {p.quote.address.city}،{" "}
            {p.quote.address.full_address || p.quote.address.street}
          </p>
          {p.quote.address.house_number && (
            <p>
              پلاک {p.quote.address.house_number} · واحد{" "}
              {p.quote.address.unit || "—"}
            </p>
          )}
          {p.quote.address.title && <p>عنوان آدرس: {p.quote.address.title}</p>}
          {p.quote.address.recipient_national_id && (
            <p>کد ملی گیرنده: {p.quote.address.recipient_national_id}</p>
          )}
          <small>کد پستی: {p.quote.address.postal_code}</small>
        </section>
        <section
          className="commerce-order-box commerce-order-wide"
          aria-label="اقلام سفارش"
        >
          <h3>
            اقلام سفارش <small>({p.quote.lines.length})</small>
          </h3>
          {p.quote.lines.map((l) => (
            <article className="commerce-order-item" key={l.offer_id}>
              <img src={base + l.image_url} alt={l.name} />
              <div>
                <b>{l.name}</b>
                <small>{l.variant_label || "تنوع پیش‌فرض"}</small>
                {l.display_variant_label && <small>نمایش در سایت · {l.display_variant_label}</small>}
                <small>قیمت واحد: {money(l.unit_price_toman)}</small>
              </div>
              <div>
                <small>تعداد {l.quantity.toLocaleString("fa-IR")}</small>
                <strong>{money(l.total_toman)}</strong>
              </div>
            </article>
          ))}
        </section>
        <section
          className="commerce-order-box commerce-order-wide"
          aria-label="مرسوله‌ها و ارسال"
        >
          <h3>مرسوله‌ها و ارسال</h3>
          <div className="commerce-order-grid">
            {p.quote.shipments.map((s) => (
              <article key={s.store_id} className="commerce-shipment-card">
                <b>{s.store_name}</b>
                <p>
                  {s.method_name} ·{" "}
                  {shippingCharge(s.collection_mode, s.fee_toman)}
                </p>
                <small>
                  وقفه تأمین: {s.lead_days} روز{" "}
                  {s.lead_day_basis === "calendar" ? "تقویمی" : "کاری"}
                </small>
                <p>
                  {deliveryPromise(s.delivery, s.delivery_from, s.delivery_to)}
                </p>
                <small>
                  {p.quote.lines
                    .filter((l) => l.store_id === s.store_id)
                    .map((l) => l.name)
                    .join("، ")}
                </small>
              </article>
            ))}
          </div>
        </section>
        </>}
        {!onlinePayment && canReadDeposits && p.deposits.length > 0 && <details
          className="commerce-order-box commerce-order-wide"
        >
          <summary>رسیدهای واریز</summary>
          {p.deposits.map((d) => (
              <article className="commerce-shipment-card" key={d.id}>
                <div className="commerce-order-heading">
                  <strong>{money(d.amount_toman)}</strong>
                  <span className={"commerce-deposit-state " + d.status}>
                    {label(d.status)}
                  </span>
                </div>
                <p>
                  {d.method_name} · {persianDigits(persianCapacityDate(d.date))}
                </p>
                <p>
                  شماره پیگیری: <b dir="ltr">{d.reference}</b>
                </p>
                {d.reason && <p>{d.reason}</p>}
                {d.receipt_id && <Receipt id={d.receipt_id} token={token} />}
              </article>
            ))}
        </details>}
      </div>
      {p.cancellation_requested && (
        <Alert severity="warning">
          درخواست لغو مشتری: {p.cancellation_reason}
        </Alert>
      )}
      {allowed && p.status !== "cancelled" && p.status !== "confirmed" && (mode === "all" || !onlinePayment) && (
        <fieldset disabled={busy}>
          <Field
            label={mode === "payment" ? "توضیح رسیدگی" : "دلیل لغو / توضیح رسیدگی"}
            value={reason}
            onChange={setReason}
          />
          {!onlinePayment && (
            <>
              <Alert severity="info">
                تأیید نهایی، مبلغ را یک‌بار از کیف پول کم و موجودی رزروشده را
                مصرف می‌کند. رزرو تا{" "}
                {new Date(p.quote.reserved_until).toLocaleString("fa-IR")} معتبر
                است.
              </Alert>
              <FormControlLabel
                control={
                  <Checkbox
                    checked={checked}
                    onChange={(e) => setChecked(e.target.checked)}
                  />
                }
                label="سفارش، تأمین اعتبار و زمان رزرو را بررسی کرده‌ام."
              />
              <Button
                variant="contained"
                disabled={
                  busy ||
                  !checked ||
                  p.status === "requires-reconfirmation" ||
                  p.shortfall_toman !== "0"
                }
                onClick={() => submit(false, reason)}
              >
                تأیید نهایی و پرداخت سفارش
              </Button>
            </>
          )}
          {mode === "all" && <Button
            color="error"
            disabled={busy || !reason.trim()}
            onClick={() => submit(true, reason)}
          >
            لغو سفارش
          </Button>}
        </fieldset>
      )}
    </>
  );
}
function RefundReview({
  refund: r,
  busy,
  allowed,
  submit,
}: {
  refund: Refund;
  busy: boolean;
  allowed: boolean;
  submit: (input: unknown) => void;
}) {
  const [ref, setRef] = useState(""),
    [date, setDate] = useState(tehranCapacityDate),
    [reason, setReason] = useState(""),
    [checked, setChecked] = useState(false);
  const referenceError=transferReferenceError(ref);
  const dateValid=validISODate(date)&&date<=tehranCapacityDate();
  return (
    <div className="financial-review-layout">
      <aside className="work-record-overview" aria-label="خلاصهٔ انتقال بانکی">
        <h3>درخواست انتقال بانکی</h3>
        <dl className="work-record-facts">
          <div><dt>مبلغ انتقال</dt><dd>{money(r.amount_toman)}</dd></div>
          <div><dt>وضعیت درخواست</dt><dd><Status value={r.status} text={label(r.status)} /></dd></div>
          {r.reference && <div><dt>کد پیگیری</dt><dd><bdi>{r.reference}</bdi></dd></div>}
        </dl>
        <p>{r.instructions}</p>
        {r.reason && <p>{r.reason}</p>}
      </aside>
      {allowed && r.status === "pending" && <section className="compact-editor-box financial-review-controls" aria-label="نتیجهٔ انتقال بانکی">
        <h3>ثبت نتیجهٔ انتقال</h3>
        <fieldset disabled={busy} className="refund-review-form">
          <Alert severity="info" className="refund-review-wide">
            این درخواست برای برداشت از کیف پول و واریز به حساب مشتری است. پس از انتقال واقعی مبلغ دقیق، کد پیگیری و تاریخ رسید بانک را وارد کنید؛ ثبت تکمیل مبلغ رزروشده را از کیف پول کم می‌کند.
          </Alert>
          <TextField label="کد پیگیری انتقال بانکی" required fullWidth value={ref} onChange={event=>setRef(event.target.value)} error={!!ref&&!!referenceError} helperText={ref&&referenceError?referenceError:"کد روی رسید بانک؛ ۳ تا ۸۰ نویسه شامل عدد، حروف لاتین یا خط تیره."} inputProps={{dir:"ltr",maxLength:80}} />
          <PersianDateField
            label="تاریخ انتقال بانکی"
            required
            value={date}
            onChange={setDate}
            max={tehranCapacityDate()}
          />
          <TextField label="شرح ثبت نتیجه" required value={reason} onChange={event=>setReason(event.target.value)} multiline minRows={2} maxRows={4} className="refund-review-wide" inputProps={{maxLength:1000}} />
          <FormControlLabel
            className="refund-review-wide"
            control={
              <Checkbox
                checked={checked}
                onChange={(e) => setChecked(e.target.checked)}
              />
            }
            label="مبلغ دقیق درخواست را به مقصد تأییدشده بازپرداخت کرده‌ام."
          />
          <Button
            variant="contained"
            disabled={busy || !checked || !!referenceError || !reason.trim() || !dateValid}
            onClick={() =>
              submit({
                id: r.id,
                version: r.version,
                complete: true,
                verified_amount_toman: r.amount_toman,
                reference: normalizeTransferReference(ref),
                date,
                reason,
              })
            }
          >
            ثبت بازپرداخت انجام‌شده
          </Button>
          <Button
            color="error"
            disabled={busy || !reason.trim()}
            onClick={() =>
              submit({ id: r.id, version: r.version, complete: false, reason })
            }
          >
            رد و آزادسازی مبلغ
          </Button>
        </fieldset>
      </section>}
    </div>
  );
}
function SettingsForm({
  token,
  settings: s,
  activeTab,
  onTabChange,
  permissions,
  categories,
  busy,
  saveError,
  save,
}: {
  token: string;
  settings: Settings;
  activeTab: string;
  onTabChange: (tab: string) => void;
  permissions: Record<string, boolean>;
  categories: { id: string; name: string }[];
  stores: { id: string; name: string }[];
  busy: boolean;
  saveError: string;
  save: (body: unknown) => Promise<void>;
}) {
  const [methods, setMethods] = useState(s.methods),
    [destination, setDestination] = useState(s.destination),
    [shipping] = useState(s.shipping),
    [packagingFee, setPackagingFee] = useState(s.packaging_fee_toman ?? "0"),
    [days, setDays] = useState(s.closed_weekdays ?? []),
    [timing, setTiming] = useState(s.shipping_timing),
    [holidays, setHolidays] = useState((s.holidays ?? []).join("\n")),
    [business, setBusiness] = useState(businessDraft(s.business));
  const can = (key: string) => !!permissions["commerce." + key];
  const patchMethod = (i: number, patch: Partial<Method>) =>
    setMethods(
      methods.map((m, index) => (index === i ? { ...m, ...patch } : m)),
    );
  function Multiple({
    caption,
    value,
    options,
    onChange,
  }: {
    caption: string;
    value: string[];
    options: { id: string; name: string }[];
    onChange: (values: string[]) => void;
  }) {
    return (
      <TextField
        select
        fullWidth
        size="small"
        margin="normal"
        label={caption}
        value={value}
        SelectProps={{ multiple: true }}
        onChange={(e) =>
          onChange(
            typeof e.target.value === "string"
              ? e.target.value.split(",")
              : e.target.value,
          )
        }
      >
        {options.map((o) => (
          <MenuItem key={o.id} value={o.id}>
            {o.name}
          </MenuItem>
        ))}
      </TextField>
    );
  }
  const [shippingParams,setShippingParams] = useSearchParams();
  const schedule = shippingParams.get("schedule") === "calendar" ? "calendar" : "timing";
  function changeSchedule(value: string) {
    const next = new URLSearchParams(shippingParams);
    if (value === "calendar") next.set("schedule",value);
    else next.delete("schedule");
    setShippingParams(next);
  }
  return (
    <div className="commerce-settings-tabs work-stack">
      <EditorTabs
        contained label="بخش‌های تنظیمات خرید و حمل"
        value={activeTab}
        onChange={onTabChange}
        disabled={busy}
        panels={[
          {
            id: "sales-control",
            label: "کنترل فروش",
            content: <PurchasePolicyPanel token={token} />,
          },
          {id:"integrations",label:"ارتباطات و سرویس‌ها",content:<IntegrationSettingsDirectory token={token}/>},
          {
            id: "address-map",
            label: "نقشهٔ نشانی",
            content: <AddressMapSettingsPanel token={token} />,
          },
          {
            id: "geography",
            label: "استان‌ها و شهرها",
            content: (
              <>
                <GeographyEditor
                  value={s.geography ?? []}
                  busy={busy}
                  allowed={can("geography.write")}
                  saveError={saveError}
                  save={(geography) => save({ version: s.version, geography })}
                />
              </>
            ),
          },
          {
            id: "payment",
            label: "پرداخت و مقصد وجه",
            content: (
              <>
                <PaymentGatewaySettings token={token} categories={categories} shipping={s.shipping}>
                  <details className="work-manual-payment">
                    <summary className="work-gateway-row">
                      <span className="work-topic-icon" aria-hidden><AccountBalanceWalletOutlined/></span>
                      <span><strong>کارت‌به‌کارت و پرداخت در محل</strong><small>حساب مقصد و شرایط مجاز</small></span>
                      <span className="work-manual-payment-action">مشاهدهٔ تنظیمات</span>
                    </summary>
                    <fieldset disabled={busy || !can("payment.settings.write")}>
                    <Alert severity="info">
                      تمام مبالغ تومان‌اند. سقف روی کل سفارش شامل ارسال سنجیده
                      می‌شود. استثنای یک دسته، همه زیرشاخه‌ها را پوشش می‌دهد.
                      برای پرداخت در محل، ریشه طلای واقعی را در مستثناها انتخاب
                      کنید.
                    </Alert>
                    {methods.map((m, i) => (
                      <details className="commerce-setting-card" key={m.id}>
                        <summary><img src={base + (m.logo_url ?? "/payment-logos/" + m.kind)} alt="" width={40} height={40} style={{objectFit:"contain",verticalAlign:"middle",marginInlineEnd:10}} />{m.name}</summary>
                        <FormControlLabel
                          control={
                            <Switch
                              checked={m.active}
                              onChange={(e) =>
                                patchMethod(i, { active: e.target.checked })
                              }
                            />
                          }
                          label="فعال"
                        />
                        <div className="commerce-grid">
                          <Field
                            label="نام روش"
                            value={m.name}
                            onChange={(name) => patchMethod(i, { name })}
                          />
                          <Field
                            label="حداقل کل سفارش (تومان)"
                            value={m.min_toman}
                            onChange={(min_toman) =>
                              patchMethod(i, { min_toman })
                            }
                          />
                          <Field
                            label="حداکثر (خالی = بدون سقف)"
                            value={m.max_toman}
                            onChange={(max_toman) =>
                              patchMethod(i, { max_toman })
                            }
                          />
                        </div>
                        <FormControlLabel
                          control={
                            <Checkbox
                              checked={m.all_categories}
                              onChange={(e) =>
                                patchMethod(i, {
                                  all_categories: e.target.checked,
                                })
                              }
                            />
                          }
                          label="همه دسته‌ها به جز موارد مستثنا"
                        />
                        {!m.all_categories && (
                          <Multiple
                            caption="دسته‌های مجاز"
                            value={m.allowed_categories}
                            options={categories}
                            onChange={(allowed_categories) =>
                              patchMethod(i, { allowed_categories })
                            }
                          />
                        )}
                        <Multiple
                          caption="دسته‌های مستثنا"
                          value={m.excluded_categories}
                          options={categories}
                          onChange={(excluded_categories) =>
                            patchMethod(i, { excluded_categories })
                          }
                        />
                        <PaymentLogoField token={token} fallback={m.kind} value={m} onChange={logo => patchMethod(i,logo)} disabled={busy || !can("payment.settings.write")} />
                        <MultiChoiceField
                          label="روش‌های ارسال مجاز"
                          value={m.shipping_method_ids ?? []}
                          options={s.shipping}
                          disabled={busy || !can("payment.settings.write")}
                          onChange={(shipping_method_ids) => patchMethod(i, { shipping_method_ids })}
                        />
                        <small>خالی یعنی امکان پرداخت با همهٔ روش‌های ارسال.</small>
                        <Field
                          label="راهنمای پرداخت"
                          value={m.instructions}
                          onChange={(instructions) =>
                            patchMethod(i, { instructions })
                          }
                          multiline
                        />
                      </details>
                    ))}
                    <details className="commerce-setting-card"><summary>اطلاعات حساب مقصد کارت‌به‌کارت</summary><div className="commerce-grid">
                      <Field
                        label="شماره کارت مقصد"
                        value={destination.card_number ?? ""}
                        onChange={(card_number) =>
                          setDestination({ ...destination, card_number })
                        }
                      />
                      <Field
                        label="نام صاحب حساب"
                        value={destination.holder}
                        onChange={(holder) =>
                          setDestination({ ...destination, holder })
                        }
                      />
                      <Field
                        label="بانک"
                        value={destination.bank}
                        onChange={(bank) =>
                          setDestination({ ...destination, bank })
                        }
                      />
                    </div></details>
                    <Button
                      variant="contained"
                      disabled={busy || !can("payment.settings.write")}
                      onClick={() =>
                        void save({
                          version: s.version,
                          payment: { methods, destination },
                        })
                      }
                    >
                      ذخیره روش‌های پرداخت و مقصد
                    </Button>
                    </fieldset>
                  </details>
                </PaymentGatewaySettings>
              </>
            ),
          },
          {
            id: "shipping",
            label: "حمل و تقویم",
            content: (
              <div className="work-stack">
                <WorkTopics label="مسیرهای حمل و تقویم" items={[
                  {to:"/shipping",label:"روش‌های حمل",description:"کرایه، پوشش مقصد و تنظیم هر روش",icon:<LocalShippingOutlined/>},
                  {to:"/store-preparation",label:"تقویم فروشگاه‌ها",description:"وقفهٔ آماده‌سازی و تعطیلی هر فروشگاه",icon:<ScheduleOutlined/>},
                ]}/>
                <section className="work-content-body compact-editor-stack compact-editor-box" aria-label="هزینه بسته‌بندی و عملیات">
                  <h2>هزینه بسته‌بندی و عملیات</h2>
                  <Field label="هزینه پیش‌فرض هر فروشگاه (تومان)" value={packagingFee} onChange={setPackagingFee} />
                  <p>این مبلغ یک بار برای هر فروشگاه در سفارش حساب می‌شود. در تنظیمات ارسال هر فروشگاه می‌توانید مبلغ جداگانه بگذارید.</p>
                  <div className="work-row-actions">
                    <Button variant="contained" disabled={busy || !can("shipping.write") || !packagingFee.trim()}
                      onClick={() => void save({ version: s.version, packaging_fee_toman: packagingFee })}>
                      ذخیره هزینه پیش‌فرض
                    </Button>
                  </div>
                </section>
                <EditorTabs contained label="تنظیمات زمان‌بندی و تقویم" value={schedule} onChange={changeSchedule} disabled={busy}
                  panels={[
                  {id:"timing",label:"زمان‌بندی سفارش",content:
                    <fieldset disabled={busy || !can("shipping.write")} className="work-content-body compact-editor-stack">
                    <h2>زمان آماده‌شدن و تحویل</h2>
                    <div className="compact-editor-grid">
                      <Field
                        label="ساعت آماده‌شدن در روز پایان وقفه (تهران)"
                        value={timing.ready_time}
                        onChange={(ready_time) =>
                          setTiming({ ...timing, ready_time })
                        }
                      />
                      <Field
                        label="مهلت پرداخت برای شروع محاسبه از همان روز"
                        value={timing.cutoff_time}
                        onChange={(cutoff_time) =>
                          setTiming({ ...timing, cutoff_time })
                        }
                      />
                      <Field
                        label="حداقل فرصت از آماده‌شدن تا شروع بازهٔ تحویل (دقیقه)"
                        type="number"
                        value={String(timing.min_slot_lead_minutes)}
                        onChange={(value) =>
                          setTiming({
                            ...timing,
                            min_slot_lead_minutes: Number(value),
                          })
                        }
                      />
                    </div>
                    <FormControlLabel
                      label="اسلات همان روز با رعایت فرصت آماده‌سازی مجاز باشد"
                      control={
                        <Checkbox
                          checked={timing.allow_same_day_slots}
                          onChange={(event) =>
                            setTiming({
                              ...timing,
                              allow_same_day_slots: event.target.checked,
                            })
                          }
                        />
                      }
                    />
                    <aside className="compact-editor-box">
                      <h3>نمونهٔ محاسبهٔ موعد</h3>
                      <p>اگر مهلت شروع همان روز ۱۲:۰۰ باشد، پرداخت ساعت ۱۳:۰۰ از اولین روز کاری بعد محاسبه می‌شود. اگر پایان وقفه به تعطیلی بیفتد، موعد به اولین روز کاری پس از تعطیلی منتقل می‌شود.</p>
                    </aside>
                    </fieldset>},
                  {id:"calendar",label:"روزهای کاری و تعطیلات",content:
                    <fieldset disabled={busy || !can("shipping.write")} className="work-content-body compact-editor-stack">
                    <h2>تقویم عمومی سایت</h2>
                    <MultiChoiceField
                      label="روزهای کاری سایت"
                      value={[0, 1, 2, 3, 4, 5, 6].filter((day) => !days.includes(day)).map(String)}
                      options={[
                        "یکشنبه",
                        "دوشنبه",
                        "سه‌شنبه",
                        "چهارشنبه",
                        "پنج‌شنبه",
                        "جمعه",
                        "شنبه",
                      ].map((name, i) => ({ id: String(i), name }))}
                      disabled={busy || !can("shipping.write")}
                      onChange={(ids) => setDays([0, 1, 2, 3, 4, 5, 6].filter((day) => !ids.includes(String(day))))}
                    />
                    <p>فروشگاه‌ها به‌صورت پیش‌فرض از این روزها استفاده می‌کنند؛ تغییر روزهای کاری هر فروشگاه از «وقفه و تقویم فروشگاه» است. تعطیلات تاریخ‌دار سایت در هر دو حالت اعمال می‌شوند.</p>
                    <PersianDatesField
                      label="تعطیلات استثنایی سایت"
                      values={holidays ? holidays.split("\n") : []}
                      onChange={values=>setHolidays(values.join("\n"))}
                      disabled={busy || !can("shipping.write")}
                    />
                    </fieldset>},
                ]}/>
                <div className="work-row-actions">
                    <Button
                      variant="contained"
                      disabled={busy || !can("shipping.write") || holidays.split("\n").filter(Boolean).some(day=>!validISODate(day))}
                      onClick={() =>
                        void save({
                          version: s.version,
                          shipping: {
                            timing,
                            methods: shipping,
                            closed_weekdays: days,
                            holidays: holidays
                              .split("\n")
                              .map((v) => v.trim())
                              .filter(Boolean),
                          },
                        })
                      }
                    >
                      ذخیره ارسال و تقویم
                    </Button>
                </div>
              </div>
            ),
          },
          {
            id: "business",
            label: "اطلاعات چریوا",
            content: <BusinessWorkspace value={business} onChange={setBusiness} busy={busy}
              allowed={can("business.write")} save={() => save({ version: s.version, business })}/>,
          },
        ].filter(panel => panel.id === activeTab)}
      />
    </div>
  );
}

function BusinessWorkspace({ value, onChange, busy, allowed, save }: {
  value: import("../../../../../packages/commerce-client/types").Business;
  onChange: (value: import("../../../../../packages/commerce-client/types").Business) => void;
  busy: boolean;
  allowed: boolean;
  save: () => Promise<void>;
}) {
  const [params, setParams] = useSearchParams();
  const selected = params.get("part");
  const tab = selected === "identity" || selected === "pages" || selected === "social" ? selected : undefined;
  function changePart(part: string) {
    const next = new URLSearchParams(params);
    if (part) next.set("part", part); else next.delete("part");
    setParams(next);
  }
  return tab ? <WorkQueue title="ویرایش اطلاعات چریوا" navigation={<div className="work-queue-toolbar">
    <Button variant="outlined" size="small" disabled={busy} onClick={() => changePart("")}>بخش‌های محتوا</Button>
  </div>} footer={<Button variant="contained" disabled={busy || !allowed} onClick={() => void save()}>ذخیرهٔ محتوای عمومی</Button>}>
      <fieldset className="business-workspace-editor" disabled={busy || !allowed}>
        <BusinessContentEditor value={value} onChange={onChange} tab={tab} onTabChange={changePart}/>
      </fieldset>
    </WorkQueue> : <WorkQueue title="بخش‌های محتوا" navigation={<div className="dashboard-queue-heading"><h2>بخش‌های محتوا</h2></div>}>
    <WorkQueueRow icon={<ContactsOutlined/>} title="پشتیبانی و تماس" description="شماره زیر نماد و ایمیل پشتیبانی"
      action={<Button size="small" variant="outlined" onClick={() => changePart("identity")}>ویرایش تماس</Button>}/>
    <WorkQueueRow icon={<ArticleOutlined/>} title="صفحات سایت" description="درباره، قوانین، حریم خصوصی، تماس، ارسال و بازگشت"
      action={<Button size="small" variant="outlined" onClick={() => changePart("pages")}>ویرایش متن</Button>}/>
    <WorkQueueRow icon={<BusinessOutlined/>} title="شبکه‌های اجتماعی" description="راه ارتباطی بله و پیوندهای فوتر"
      action={<Button size="small" variant="outlined" onClick={() => changePart("social")}>ویرایش پیوندها</Button>}/>
  </WorkQueue>;
}
const settingsTopics = [
  ["sales-control", "کنترل فروش", "شرایط ثبت سفارش در سایت"],
  ["payment", "پرداخت، درگاه و مقصد وجه", "درگاه‌ها، طرح‌ها و حساب کارت‌به‌کارت"],
  ["shipping", "حمل و تقویم عمومی", "قواعد زمان‌بندی و تعطیلات چریوا"],
  ["geography", "جغرافیا و نقشه", "جست‌وجوی شهر و استان در فهرست مقصدهای ارسال"],
  ["integrations", "پیامک، بله و سرویس‌ها", "تنظیم ارتباطات و گروه‌های اعلان"],
  ["address-map", "نقشهٔ نشانی", "سرویس انتخاب موقعیت گیرنده"],
  ["business", "اطلاعات و محتوای چریوا", "هویت، تماس، صفحات محتوایی و فوتر"],
] as const;

const topicIcons = {
  "sales-control": FlagOutlined,
  payment: AccountBalanceWalletOutlined,
  shipping: LocalShippingOutlined,
  geography: LocationCityOutlined,
  integrations: SettingsInputAntennaOutlined,
  "address-map": MapOutlined,
  business: BusinessOutlined,
};
function IntegrationSettingsDirectory({ token }: { token: string }) {
  const [params, setParams] = useSearchParams();
  const { role } = useWorkspace();
  if (params.get("service") === "sms" && role === "super-admin") return <>
    <div className="work-record-tools work-row-actions">
      <Button component={Link} to="?tab=integrations" variant="outlined">فهرست سرویس‌ها</Button>
    </div>
    <WorkNavigation label="بخش‌های پیامک" items={[
      { to: "?tab=integrations&service=sms", label: "اتصال و OTP", current: params.get("sms_view") !== "templates" },
      { to: "?tab=integrations&service=sms&sms_view=templates", label: "الگوهای پیامک", current: params.get("sms_view") === "templates" },
    ]}/>
    {params.get("sms_view") === "templates" ? <SMSTemplatesPanel token={token}/> : <SMSSettingsPanel token={token}/>}
  </>;
  if (params.get("service") === "torob-feed" && role === "super-admin") return <>
    <div className="work-record-tools">
      <Button component={Link} to="?tab=integrations" variant="outlined">فهرست سرویس‌ها</Button>
    </div>
    <TorobFeedSettingsPanel token={token}/>
  </>;
  if (params.get("service") === "bale") return <>
    <div className="work-record-tools">
      <Button component={Link} to="?tab=integrations" variant="outlined">فهرست سرویس‌ها</Button>
    </div>
    <IntegrationSettingsPanel token={token}/>
  </>;
  return <WorkQueue title="سرویس‌ها" navigation={<div className="dashboard-queue-heading"><h2>سرویس‌ها</h2></div>}>
    <WorkQueueRow icon={<SettingsInputAntennaOutlined/>} title="بله" description="تنظیم بازو و گروه‌های اعلان"
      action={<Button size="small" variant="outlined" onClick={() => {
        const next = new URLSearchParams(params);
        next.set("service", "bale");
        setParams(next);
      }}>تنظیم بله</Button>}/>
    <WorkQueueRow icon={<SettingsInputAntennaOutlined/>} title="پیامک و OTP" description="قالب‌های پیامک ورود و سفارش، و سابقهٔ اعلان‌ها"
      action={role === "super-admin" ? <Button component={Link} to="?tab=integrations&service=sms" size="small" variant="outlined">تنظیم پیامک</Button>
        : <Button component={Link} to="/notifications" size="small" variant="outlined">مشاهدهٔ اعلان‌ها</Button>}/>
    {role === "super-admin" && <WorkQueueRow icon={<SettingsInputAntennaOutlined/>} title="فید محصولات ترب"
      description="نشانی فید و کلید عمومی اعتبارسنجی درخواست‌های ترب"
      action={<Button component={Link} to="?tab=integrations&service=torob-feed" size="small" variant="outlined">تنظیم فید ترب</Button>}/>}
    <WorkQueueRow icon={<MapOutlined/>} title="سرویس نقشه" description="کلید اتصال و وضعیت سرویس نشانی"
      action={<Button component={Link} to="?tab=address-map" size="small" variant="outlined">تنظیم نقشه</Button>}/>
  </WorkQueue>;
}
function SettingsDirectory() {
  const { can } = useWorkspace();
  const [searchOpen, setSearchOpen] = useState(false);
  const [search, setSearch] = useState("");
  const query = search.trim();
  const cards = [
    { id: "payment", label: "پرداخت، درگاه و مقصد وجه", description: "روش‌های پرداخت، طرح‌های دیجی‌پی، کیف پول و حساب کارت‌به‌کارت" },
    { id: "sales-control", label: "کنترل فروش", description: "فعال‌بودن ثبت سفارش، محدودیت دسترسی و اثر تغییر در سایت" },
    { id: "integrations", label: "پیامک، بله و سرویس‌ها", description: "اتصال سرویس، گروه اعلان و نتیجهٔ آزمون" },
    { id: "shipping", label: "حمل، تقویم و ظرفیت", description: "پوشش، روزهای تعطیل و تنظیمات فروشگاه" },
    { id: "geography", label: "جغرافیا و نقشه", description: "استان، شهر، پوشش مقصد و سرویس نقشهٔ نشانی" },
    { id: "business", label: "اطلاعات و محتوای چریوا", description: "تماس، شمارهٔ پشتیبانی، فوتر و متن صفحات" },
  ] as const;
  const additional = [
    { id: "address-map", label: "نقشهٔ نشانی", description: "سرویس انتخاب موقعیت گیرنده" },
  ] as const;
  const topics = [...cards, ...(query ? additional : [])]
    .filter(card => (card.label + " " + card.description).includes(query))
    .map(card => {
      const Icon = topicIcons[card.id];
      return { ...card, to: "/commerce-settings?tab=" + card.id, icon: <Icon/> };
    });
  return <>
    <PageHeader title="تنظیمات و اتصال‌ها" description="تنظیمات هر موضوع صفحه و ذخیرهٔ مستقل دارد." areaNavigation={false}
      action={<Button variant="outlined" startIcon={<SearchOutlined/>} aria-expanded={searchOpen}
        onClick={() => {setSearchOpen(!searchOpen);setSearch("");}}>جست‌وجو در تنظیمات</Button>}/>
    {searchOpen && <TextField autoFocus size="small" label="موضوع تنظیمات" value={search}
      onChange={event => setSearch(event.target.value)} className="settings-directory-search"/>}
    {topics.length ? <div className="settings-directory-topics"><WorkTopics label="موضوع‌های تنظیمات" items={topics}/></div> :
      <Alert severity="info">موضوعی با این عبارت پیدا نشد.</Alert>}
    {!query && <div className="dashboard-work-queues settings-directory-queues">
      <WorkQueue title="تنظیمات حساس" navigation={<div className="dashboard-queue-heading"><h2>تنظیمات حساس</h2></div>}>
        <WorkQueueRow icon={<FlagOutlined/>} title="وضعیت ثبت سفارش" description="وضعیت فروش و اثر تغییر قبل از ذخیره"
          action={<Button component={Link} to="/commerce-settings?tab=sales-control" size="small" variant="outlined">باز کردن</Button>}/>
        <WorkQueueRow icon={<AccountBalanceWalletOutlined/>} title="پیکربندی درگاه" description="گزینه‌های مشترک و تنظیمات مختص درگاه"
          action={<Button component={Link} to="/commerce-settings?tab=payment" size="small" variant="outlined">باز کردن</Button>}/>
      </WorkQueue>
      <WorkQueue title="راهنما و تنظیمات مرتبط" navigation={<div className="dashboard-queue-heading"><h2>راهنما و تنظیمات مرتبط</h2></div>}>
        <WorkQueueRow icon={<HelpOutline/>} title="راهنمای هر صفحه" description="مثال تصویری و اقدام بعدی در همان فرم"
          action={<PageGuide label="راهنمای تنظیمات" section="settings" seller={false}/>}/>
        <WorkQueueRow icon={<MapOutlined/>} title="نقشهٔ نشانی" description="سرویس انتخاب موقعیت گیرنده"
          action={<Button component={Link} to="/commerce-settings?tab=address-map" size="small" variant="outlined">باز کردن</Button>}/>
        {can("sales-methods.read","management") && <WorkQueueRow icon={<AccountBalanceWalletOutlined/>} title="روش‌های فروش و مارکاپ"
          description="قواعد فروش نقدی، اعتباری و اقساطی"
          action={<Button component={Link} to="/sales-methods" size="small" variant="outlined">باز کردن</Button>}/>}
      </WorkQueue>
    </div>}
  </>;
}

export function SellerCheckoutPage({ token }: { token: string }) {
  const { state } = useWorkspace();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const tab = params.get("tab") === "supply" ? "supply" : "orders";
  const status = params.get("status") ?? "";
  const search = params.get("q") ?? "";
  const activeStore = params.get("store") ?? "";
  const [expanded,setExpanded] = useState("");
  const [searchDraft,setSearchDraft] = useState(search);
  useEffect(() => {setSearchDraft(search);setExpanded("");}, [search,status,activeStore]);
  const normalized = (value: string) => value.replace(/[۰-۹٠-٩]/g, digit => String(digit.charCodeAt(0) - (digit >= "۰" ? 1776 : 1632))).trim();
  const legacyStates: Record<string, string[]> = {
    work: ["placed", "awaiting-supply", "supply-exception", "on-hold", "confirmed"],
    ready: ["supplied", "preparing", "packing", "ready-to-ship", "awaiting-dispatch"],
  };
  const changeFilters = (changes: Record<string,string>) => {
    const next = new URLSearchParams(params);
    Object.entries(changes).forEach(([key,value]) => value ? next.set(key,value) : next.delete(key));
    setParams(next);
  };
  const orderList = useSellerOrderList(token);
  const rows = orderList.data ?? null;
  const error = orderList.error?.message ?? "";
  const load = async () => { await orderList.refetch(); };
  const storeOptions = [...new Set((rows ?? []).map(row => row.store_id))].map(id => ({
    id, name: state.stores?.find(store => store.id === id)?.name || "فروشگاه مجاز",
  }));
  const visible = (rows ?? []).filter(row => !activeStore || row.store_id === activeStore);
  const states = legacyStates[status];
  const menuStatus = sellerOrderStatusMenu.find(item => item.id === status);
  const queueIcons = [<ScheduleOutlined/>, <AssignmentOutlined/>, <LocalShippingOutlined/>, <DoneAllOutlined/>];
  const queues = sellerOrderStatusMenu.map((item, index) => ({
    ...item, icon: queueIcons[index], count: visible.filter(row => sellerOrderMatches(row, item)).length,
  })).filter(item => item.count > 0);
  const filtered = visible.filter(row => (!search || normalized([row.purchase_number,...row.items.map(item=>item.name)].join(" "))
    .toLowerCase().includes(normalized(search).toLowerCase())) && (menuStatus ? sellerOrderMatches(row, menuStatus) : !states || states.includes(row.status)));
  const paged = usePagedRows(filtered);
  return <>
    <PageHeader title={menuStatus?.name ?? "سفارش‌های فروشگاه"} description="سفارش‌های نیازمند تأمین، آماده‌سازی و ارسال را پیگیری کنید."/>
    {queues.length > 0 && <WorkMetrics label="صف‌های سفارش فروشگاه" items={queues.map(item => ({
      title:item.name, icon:item.icon, value:rows ? persianDigits(String(item.count)) : "—",
      active:status === item.id, onClick:() => changeFilters({status: status === item.id ? "" : item.id, tab:""}),
    }))}/>}
    {error && <Alert severity="error" action={<Button onClick={() => void load()}>تلاش مجدد</Button>}>{error}</Alert>}
    <EditorTabs contained label="سفارش‌های فروشگاه" value={tab} onChange={value => {
      if (value === "shipments") navigate("/shipments");
      else changeFilters({tab:value === "orders" ? "" : value});
    }} panels={[
      {id:"orders",label:"همهٔ سفارش‌ها",content:tab === "orders" && <WorkQueue title="سفارش‌های فروشگاه"
        busy={rows === null && !error}
        empty={!filtered.length ? status || search || activeStore ? "سفارشی با این فیلترها پیدا نشد." : "هنوز سفارشی برای فروشگاه شما ثبت نشده است." : undefined}
        actions={<Button variant="outlined" disabled={rows===null&&!error} onClick={()=>void load()}>به‌روزرسانی</Button>}
        footer={filtered.length>paged.controls.size && <PaginationControls {...paged.controls}/>}
        filters={<form className="work-filter-bar" onSubmit={event => {event.preventDefault();changeFilters({q:searchDraft});}}>
          <TextField placeholder="شماره سفارش یا نام کالا" inputProps={{"aria-label":"شماره سفارش"}} value={searchDraft} onChange={event => setSearchDraft(event.target.value)}/>
          <Button type="submit" variant="outlined">جست‌وجو</Button>
          {storeOptions.length > 1 && <ChoiceField label="فروشگاه" clearLabel="همهٔ فروشگاه‌ها" value={activeStore} options={storeOptions} onChange={store => changeFilters({store})}/>}
          {(search || status || activeStore) && <Button onClick={() => {setSearchDraft("");changeFilters({q:"",status:"",store:""});}}>پاک‌کردن</Button>}
        </form>}>
        {paged.rows.map(row => {
          const open = expanded === row.id;
          const nextAction = row.allowed_actions?.find(action => Object.prototype.hasOwnProperty.call(orderActionLabels, action));
          const title = "سفارش " + (persianDigits(row.purchase_number) || "قدیمی");
          return <div key={row.id} className="seller-queue-entry">
            <WorkQueueRow icon={nextAction === "ship" ? <LocalShippingOutlined/> : <ScheduleOutlined/>}
              title={<Link to={"/orders/" + encodeURIComponent(row.id)}>{title}</Link>}
              description={<>{storeOptions.find(store=>store.id===row.store_id)?.name} · {row.city} · {row.shipping_method}
                {row.items.length>0 && <small>{row.items[0].name} × {row.items[0].quantity.toLocaleString("fa-IR")}{row.items.length>1 && " و سایر اقلام"}</small>}</>}
              status={<div className="seller-queue-status"><Status value={row.status} text={label(row.status)}/><Status value={row.payment_status} text={label(row.payment_status)}/></div>}
              action={<Button variant={nextAction && !open ? "contained" : "outlined"} aria-expanded={open} onClick={()=>setExpanded(open?"":row.id)}>
                {open ? "بستن جزئیات" : nextAction ? orderActionLabels[nextAction] : "مشاهدهٔ سفارش"}
              </Button>}/>
            {open && <div className="work-queue-detail">
              <dl className="work-record-facts"><div><dt>روش ارسال</dt><dd>{row.shipping_method || "—"}</dd></div>
                <div><dt>کرایه</dt><dd>{shippingCharge(row.collection_mode,row.shipping_fee_toman ?? "0")}</dd></div>
                {row.delivery_from && <div><dt>بازهٔ ارسال</dt><dd>{deliveryPromise(row.delivery,row.delivery_from,row.delivery_to)}</dd></div>}
              </dl>
              <div className="order-items-inline">{row.items.map((item,index)=><article key={index}><strong>{item.name}</strong><span>{item.quantity.toLocaleString("fa-IR")} عدد · {money(item.unit_price_toman)}</span></article>)}</div>
              <div className="seller-order-actions">
                <Button component={Link} to={"/orders/" + encodeURIComponent(row.id)} variant="outlined">پروندهٔ کامل سفارش</Button>
                {row.can_print && <SellerOrderPrintButtons id={row.id}/>}
              </div>
              <OrderOperationsPanel id={row.id} onChanged={load}/>
            </div>}
          </div>;
        })}
      </WorkQueue>},
      {id:"supply",label:"مهلت تأمین",content:tab === "supply" && <SupplyOverduePanel/>},
      {id:"shipments",label:"مرسوله‌ها",content:null},
    ]}/>
  </>;
}
