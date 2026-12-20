import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Checkbox, Dialog, DialogActions, DialogContent, TextField } from "@mui/material";
import { AccountBalanceWalletOutlined, EventOutlined, PaymentsOutlined } from "@mui/icons-material";
import { Link, useSearchParams } from "react-router-dom";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { apiDownload, apiRequest, apiUpload } from "../../shared/api";
import { DataTable, PageHeader, WorkMetrics } from "../../shared/components";
import { dateTime, money, number } from "../../shared/format";
import { GuidedFormTitle } from "../../shared/section-help";
import { useWorkspace } from "../../shared/workspace";
import { FinanceReportPage } from "./finance-report-page";
import { localStart, tehranToday, toRial } from "./finance-form";

export type StoreBalance = { store_id: string; store_name?: string; closing_payable: number; ready: number; available: number; closing_recoverable: number; next_at?: string; unscheduled: number };
type Line = {
  id: string; item_id: string; item_name: string; order_id: string; order_number?: string; remaining: number; available: number;
  entitlement: number; due_at?: string; gross: number; commission: number; paid: number; offset: number; status: string;
  seller_discount: number; marketplace_discount: number; returns: number; reserved: number;
};
type Payment = {
  id: string; source_id: string; kind: string; amount: number; occurred_at: string; reference?: string; direction?: string; has_receipt?: boolean;
  allocations?: { item_id?: string; order_id: string; order_number?: string; amount: number; offset?: number }[];
};
export type SettlementOverview = { store_balances?: StoreBalance[]; order_balances?: Line[]; trace?: Payment[] };
type Directory = { stores?: { id: string; name: string }[] };
const orderPath = (id: string) => "/orders/" + encodeURIComponent(id);
const orderLabel = (order: { order_id: string; order_number?: string }) => order.order_number || "شمارهٔ سفارش ثبت نشده";
const displayDate = (date?: string) => date ? dateTime(date) : "—";

export function SellerSettlementPage({ embedded = false }: { embedded?: boolean }) {
  const { surface, authToken, can } = useWorkspace();
  const seller = surface === "seller";
  const canPay = !seller && can("finance.record", "finance") && can("finance.approve", "finance");
  const [params, setParams] = useSearchParams();
  const openPayout = params.get("pay") === "1";
  function closePayout() {
    setPaying(false);
    if (openPayout) {
      const next = new URLSearchParams(params);
      next.delete("pay");
      setParams(next, { replace: true });
    }
  }
  const [search, setSearch] = useState("");
  const [paying, setPaying] = useState(false);
  const [showReport, setShowReport] = useState(false);
  const [notice, setNotice] = useState("");
  const [downloadError, setDownloadError] = useState("");
  const client = useQueryClient();
  const prefix = "/" + surface + "/finance/";
  const overviewPath = prefix + "reports?settlement_overview=true";
  const baseKey = ["seller-settlements", surface, authToken];
  const overview = useQuery({ queryKey: [...baseKey, "all"], queryFn: () => apiRequest<SettlementOverview>(overviewPath, authToken) });
  const directory = useQuery({ queryKey: ["finance-tools", authToken, "directory"], enabled: !seller,
    queryFn: () => apiRequest<Directory>(prefix + "directory", authToken) });
  const reported = overview.data?.store_balances ?? [];
  const storedIDs = new Set(reported.map(store => store.store_id));
  const stores: StoreBalance[] = [...reported, ...(directory.data?.stores ?? []).filter(store => !storedIDs.has(store.id)).map(store => ({
    store_id: store.id, store_name: store.name, closing_payable: 0, ready: 0, available: 0, closing_recoverable: 0, unscheduled: 0,
  }))].sort((a, b) => b.closing_payable - a.closing_payable || (a.store_name || "فروشگاه سابق").localeCompare(b.store_name || "فروشگاه سابق", "fa"));
  const storeID = params.get("store") || (seller && stores.length === 1 ? stores[0].store_id : "");
  const selected = stores.find(store => store.store_id === storeID);
  const details = useQuery({
    queryKey: [...baseKey, "store", storeID], enabled: Boolean(storeID),
    queryFn: () => apiRequest<SettlementOverview>(overviewPath + "&store_id=" + encodeURIComponent(storeID), authToken),
  });
  const lines = [...(details.data?.order_balances ?? [])].sort((a, b) => Number(b.remaining > 0) - Number(a.remaining > 0) || a.id.localeCompare(b.id));
  const shownStore = details.data?.store_balances?.find(store => store.store_id === storeID) ?? selected;
  const payments = (details.data?.trace ?? []).filter(row => row.kind === "settlement_payment")
    .slice().sort((a, b) => b.occurred_at.localeCompare(a.occurred_at));
  const balanceStatus: Record<string, string> = { awaiting_payment: "منتظر پرداخت", awaiting_delivery: "منتظر تحویل", awaiting_gateway_receipt: "منتظر وصول درگاه", missing_policy: "بدون دورهٔ تسویه", invalid_policy: "دوره نیازمند بررسی", missing_snapshot: "اطلاعات ناقص" };
  const eligible = lines.filter(row => row.available > 0)
    .sort((a, b) => (a.due_at ?? "9999").localeCompare(b.due_at ?? "9999") || a.id.localeCompare(b.id));
  const total = (key: "closing_payable" | "ready" | "closing_recoverable") => (storeID ? shownStore ? [shownStore] : [] : stores)
    .reduce((sum, store) => sum + store[key], 0);
  const visible = stores.filter(store => (store.store_name || "فروشگاه سابق").includes(search.trim()));
  const refresh = () => Promise.all([
    client.invalidateQueries({ queryKey: baseKey }),
    client.invalidateQueries({ queryKey: ["finance-tools", authToken] }),
    client.invalidateQueries({ queryKey: ["finance-report"] }),
  ]);

  async function download(row: Payment) {
    setDownloadError("");
    try {
      const file = await apiDownload(prefix + "settlement-payments/" + encodeURIComponent(row.source_id) + "/receipt", authToken);
      const url = URL.createObjectURL(file);
      const anchor = Object.assign(document.createElement("a"), { href: url, download: "payout-receipt.png" });
      anchor.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (error) {
      setDownloadError(error instanceof Error ? error.message : "دریافت رسید انجام نشد.");
    }
  }

  return <>
    {!embedded && <PageHeader title={seller ? "مالی فروشگاه" : "بدهی و تسویهٔ فروشندگان"} areaNavigation={false}
      description={selected ? selected.store_name || "فروشگاه سابق" : seller ? "مانده، موعد پرداخت و واریزی‌های فروشگاه‌هایتان" : "ماندهٔ کل، ریز سفارش‌های هر فروشگاه و ثبت واریز"}
      action={<>
        {storeID && (!seller || stores.length > 1) && <Button component={Link} to="/seller-settlements">فهرست فروشگاه‌ها</Button>}
      </>} />}
    {embedded && storeID && <div className="work-filter-bar">
      <strong>{selected?.store_name ?? "ریز حساب فروشگاه"}</strong>
      <Button component={Link} to="/seller-settlements" size="small">بازگشت به فهرست</Button>
    </div>}
    {overview.error && <Alert severity="error">{overview.error.message}</Alert>}
    {directory.error && <Alert severity="error">{directory.error.message}</Alert>}
    {notice && <Alert severity="success" onClose={() => setNotice("")}>{notice}</Alert>}
    {!seller && !storeID && stores.some(store => store.ready > 0) && <Alert severity="info">
      {number(stores.filter(store => store.ready > 0).length)} فروشگاه موعد تسویهٔ رسیده و مبلغ آزاد دارد.
    </Alert>}
    <WorkMetrics label="خلاصهٔ مانده" items={[
      { title: storeID ? seller ? "ماندهٔ طلب" : "ماندهٔ بدهی فروشگاه" : seller ? "کل ماندهٔ طلب" : "کل بدهی به فروشندگان", value: overview.isSuccess ? money(total("closing_payable")) : "—", icon: <AccountBalanceWalletOutlined /> },
      { title: "سررسید رسیده", value: overview.isSuccess ? money(total("ready")) : "—", note: "موعد رسیده و مبلغ آزاد", icon: <EventOutlined /> },
      { title: "قابل وصول بابت برگشت", value: overview.isSuccess ? money(total("closing_recoverable")) : "—", note: "مبلغ اضافه‌پرداخت‌شده", icon: <PaymentsOutlined /> },
    ]} />
    {!storeID ? <DataTable rows={visible.map(store => ({ ...store, id: store.store_id }))} loading={overview.isPending}
      filters={<div className="work-filter-bar"><TextField size="small" label="جست‌وجوی فروشگاه" value={search} onChange={event => setSearch(event.target.value)} /></div>}
      refresh={refresh} showExport={false} columns={[
        { title: "فروشگاه", render: row => row.store_name || "فروشگاه سابق" },
        { title: "مانده", render: row => <strong>{money(row.closing_payable)}</strong> },
        { title: "سررسید رسیده", render: row => money(row.ready) },
        { title: "موعد بعدی", render: row => displayDate(row.next_at) },
        { title: "عملیات", render: row => <div className="work-heading-actions">
          <Button component={Link} to={"/seller-settlements?store=" + encodeURIComponent(row.id)} size="small">ریز سفارش‌ها و واریزها</Button>
          {canPay && row.available > 0 && <Button component={Link} to={"/seller-settlements?store=" + encodeURIComponent(row.id) + "&pay=1"} size="small" variant="outlined">ثبت واریز</Button>}
        </div> },
      ]} /> : <>
      {details.error && <Alert severity="error">{details.error.message}</Alert>}
      {!!shownStore?.unscheduled && <Alert severity="info">
        {money(shownStore.unscheduled)} هنوز موعد تسویه ندارد. برای اقلام دارای ماندهٔ آزاد می‌توانید واریز ثبت کنید.
      </Alert>}
      {canPay && details.isSuccess && !eligible.length && <Alert severity="info">
        {lines.some(row => row.reserved > 0) ? "ماندهٔ آزاد برای واریز جدید وجود ندارد. مبالغ رزروشده را در اسناد تسویه پیگیری کنید." : "در این فروشگاه قلمی با ماندهٔ آزاد برای واریز وجود ندارد."}
      </Alert>}
      {lines.some(row => row.status === "missing_snapshot") && <Alert severity="warning">بعضی سفارش‌های قدیمی اطلاعات مالی لازم برای محاسبهٔ مانده را ندارند. این اقلام با وضعیت «ناقص» در فهرست آمده‌اند.</Alert>}
      <section className="work-queue">
        <h2>ریز ماندهٔ سفارش‌ها</h2>
        <DataTable key={storeID} rows={lines} loading={details.isPending} refresh={refresh} showExport={false}
          empty={details.isError ? "دریافت ریز سفارش‌ها ناموفق بود." : "سفارشی برای این فروشگاه در ریز مالی پیدا نشد."}
          rowDetails={row => <dl>
            <dt>تخفیف از سهم فروشگاه</dt><dd>{money(row.seller_discount)}</dd>
            <dt>تخفیف از سهم چریوا</dt><dd>{money(row.marketplace_discount)}</dd>
            <dt>تعدیل برگشت</dt><dd>{money(row.returns)}</dd>
            <dt>رزروشده در سندهای دیگر</dt><dd>{money(row.reserved)}</dd>
            <dt>مبلغ آزاد برای پرداخت</dt><dd>{money(row.available)}</dd>
          </dl>}
          actions={canPay && <Button variant="contained" disabled={!eligible.length} onClick={() => setPaying(true)}>ثبت واریز دستی</Button>}
          columns={[
            { title: "سفارش و کالا", render: row => <><Link to={orderPath(row.order_id)}>{orderLabel(row)}</Link><br />{row.item_name || "نام کالا ثبت نشده"}</> },
            { title: "فروش پیش از تخفیف", render: row => money(row.gross) },
            { title: "کمیسیون جداگانه", render: row => money(row.commission) },
            { title: "سهم فروشگاه", render: row => money(row.entitlement) },
            { title: "واریز و تهاتر", render: row => money(row.paid + row.offset) },
            { title: "مانده", render: row => row.status === "missing_snapshot" ? "ناقص" : <strong>{money(row.remaining)}</strong> },
            { title: "موعد", render: row => row.due_at ? displayDate(row.due_at) : balanceStatus[row.status] ?? "—" },
          ]} />
      </section>
      <section className="work-queue">
        <h2>سابقهٔ واریز و تسویه</h2>
        {downloadError && <Alert severity="error" onClose={() => setDownloadError("")}>{downloadError}</Alert>}
        <DataTable rows={payments} loading={details.isPending} showExport={false} rowDetails={row => <ul>
          {(row.allocations ?? []).map((item, index) => <li key={item.item_id ?? index}><Link to={orderPath(item.order_id)}>{orderLabel(item)}</Link> · {money(item.amount)}{item.offset ? " · تهاتر " + money(item.offset) : ""}</li>)}
        </ul>} columns={[
          { title: "تاریخ", render: row => displayDate(row.occurred_at) },
          { title: "نوع", render: row => row.direction === "seller_payout" ? "واریز به فروشگاه" : row.direction === "seller_return_recovery" ? "وصول بابت برگشت" : row.direction === "seller_commission_collection" ? "وصول کمیسیون" : row.direction === "offset" ? "تهاتر" : "تسویه" },
          { title: "مبلغ", render: row => money(row.amount) },
          { title: "شماره پیگیری", render: row => row.reference || "—" },
          { title: "رسید", render: row => row.has_receipt ? <Button size="small" onClick={() => void download(row)}>دریافت رسید</Button> : "—" },
        ]} />
      </section>
    </>}
    {seller && <details className="work-queue finance-seller-report" onToggle={event => setShowReport(event.currentTarget.open)}>
      <summary>گردش مالی و ریز کمیسیون</summary>
      {showReport && <FinanceReportPage key={storeID} embedded storeContext={storeID} />}
    </details>}
    {canPay && (paying || openPayout) && shownStore && eligible.length > 0 && <ManualPayout key={storeID} token={authToken} store={shownStore} lines={eligible} close={closePayout}
      onSaved={() => { closePayout(); setNotice("واریز ثبت شد و ماندهٔ سفارش‌های انتخابی به‌روز شد."); void refresh(); }} />}
  </>;
}

function ManualPayout({ token, store, lines, close, onSaved }: { token: string; store: StoreBalance; lines: Line[]; close: () => void; onSaved: () => void }) {
  const [amount, setAmount] = useState("");
  const [day, setDay] = useState(tehranToday);
  const [reference, setReference] = useState("");
  const [receipt, setReceipt] = useState<File>();
  const [chosen, setChosen] = useState<string[]>(() => lines.slice(0, 100).map(row => row.id));
  const [key] = useState(() => crypto.randomUUID());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const selected = lines.filter(row => chosen.includes(row.id));
  const maximum = selected.reduce((total, row) => total + row.available, 0);
  let requested = 0;
  try { requested = toRial(amount); } catch { /* The submit handler shows the numeric validation. */ }
  let remaining = requested;
  const allocation = selected.flatMap(row => {
    const share = Math.min(row.available, remaining);
    remaining -= share;
    return share > 0 ? [{ source_type: "seller_item", source_id: row.item_id, source_amount: row.entitlement, amount: share }] : [];
  });
  const byItem = new Map(allocation.map(line => [line.source_id, line.amount]));
  const relevant = requested ? selected.filter(row => byItem.has(row.item_id)) : selected;
  const beforeDue = relevant.some(row => row.due_at && day && day < new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Tehran", year: "numeric", month: "2-digit", day: "2-digit",
  }).format(new Date(row.due_at)));
  const unscheduled = relevant.some(row => !row.due_at);

  async function submit() {
    setError("");
    try {
      const paid = toRial(amount);
      if (!day || paid <= 0 || paid > maximum) throw new Error("تاریخ و مبلغی بین صفر و سقف انتخاب‌شده وارد کنید.");
      if (chosen.length > 100) throw new Error("در هر واریز حداکثر ۱۰۰ قلم را انتخاب کنید.");
      if (!reference.trim() && !receipt) throw new Error("شمارهٔ پیگیری یا تصویر رسید را وارد کنید.");
      if (receipt && (receipt.size > 2 * 1024 * 1024 || receipt.size === 0)) throw new Error("تصویر رسید باید حداکثر ۲ مگابایت باشد.");
      setBusy(true);
      const body = new FormData();
      body.set("input", JSON.stringify({
        settlement: { kind: "seller_payout", party_id: store.store_id, currency: "IRR", idempotency_key: key, lines: allocation },
        payment: { amount: paid, effective_at: localStart(day), reference: reference.trim() },
      }));
      if (receipt) body.set("receipt", receipt);
      await apiUpload("/backoffice/finance/manual-payouts", token, body);
      onSaved();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "ثبت تسویه انجام نشد.");
    } finally { setBusy(false); }
  }

  return <Dialog open fullWidth maxWidth="md" scroll="paper" onClose={busy ? undefined : close}>
    <GuidedFormTitle>ثبت واریز به {store.store_name || "فروشگاه سابق"}</GuidedFormTitle>
    <form className="finance-editor" onSubmit={event => { event.preventDefault(); void submit(); }}>
      <DialogContent dividers className="finance-editor-content">
        <Alert severity="info">اطلاعات واریزی را که انجام داده‌اید وارد کنید. مبلغ بین اقلام انتخابی، به‌ترتیب زودترین موعد، تخصیص می‌یابد.</Alert>
        {beforeDue && <Alert severity="warning">تاریخ واریز برای بخشی از این مبلغ زودتر از موعد تسویه است.</Alert>}
        {unscheduled && <Alert severity="warning">برای بعضی اقلام انتخابی هنوز موعد تسویه تعیین نشده است.</Alert>}
        {error && <Alert severity="error">{error}</Alert>}
        <fieldset className="finance-editor-section" disabled={busy}>
          <div className="finance-editor-grid">
            <TextField label="مبلغ واریز (تومان)" required value={amount} inputProps={{ inputMode: "numeric" }} onChange={event => setAmount(event.target.value)} />
            <PersianDateField label="تاریخ واقعی واریز" required disabled={busy} value={day} onChange={setDay} />
            <TextField label="شماره پیگیری بانکی" value={reference} onChange={event => setReference(event.target.value)} inputProps={{ maxLength: 160 }} />
            <div className="finance-editor-file">
              <Button component="label" variant="outlined" disabled={busy}>{receipt?.name ?? "بارگذاری تصویر رسید"}
                <input hidden type="file" accept="image/png,image/jpeg,image/webp" onChange={event => setReceipt(event.target.files?.[0])} />
              </Button>
              {receipt && <Button disabled={busy} onClick={() => setReceipt(undefined)}>برداشتن فایل</Button>}
            </div>
          </div>
        </fieldset>
        <p className="finance-editor-selection">اقلام انتخاب‌شده {number(chosen.length)} · سقف قابل پرداخت {money(maximum)}</p>
        <div style={{ maxHeight: "min(38vh, 360px)", overflow: "auto" }}>
          <DataTable rows={lines} searchable={false} showExport={false} columns={[
            { title: "انتخاب", render: row => <Checkbox size="small" checked={chosen.includes(row.id)} disabled={busy}
              inputProps={{ "aria-label": "تسویهٔ " + row.item_name + " از سفارش " + orderLabel(row) }}
              onChange={event => setChosen(previous => event.target.checked ? [...previous, row.id] : previous.filter(id => id !== row.id))} /> },
            { title: "سفارش و کالا", render: row => <>{orderLabel(row)}<br />{row.item_name || "نام کالا ثبت نشده"}</> },
            { title: "موعد", render: row => displayDate(row.due_at) },
            { title: "قابل تخصیص", render: row => money(row.available) },
            { title: "سهم از این واریز", render: row => money(byItem.get(row.item_id) ?? 0) },
          ]} />
        </div>
      </DialogContent>
      <DialogActions><Button disabled={busy} onClick={close}>انصراف</Button><Button disabled={busy} type="submit" variant="contained">ثبت قطعی واریز</Button></DialogActions>
    </form>
  </Dialog>;
}
