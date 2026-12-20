import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AccountBalanceWalletOutlined, AccountBalanceOutlined, PaymentsOutlined } from "@mui/icons-material";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { Link, useSearchParams } from "react-router-dom";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { addISODays, validISODate } from "../../../../../packages/date-controls/calendar";
import { localStart } from "./finance-form";
import { apiRequest } from "../../shared/api";
import { DataTable, PageHeader, Status, WorkMetrics } from "../../shared/components";
import { dateTime, labels, money, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";

type FinanceRow = {
  id: string;
  kind: string;
  source_id: string;
  order_id?: string;
  expected_at?: string;
  direction?: string;
  reference?: string;
  allocations?: { order_id: string; order_number?: string; amount: number; offset?: number }[];
  commission_components?: { item_id: string; name: string; base_amount: number; amount: number; rate_bps: number }[];
  order_number?: string;
  store_id?: string;
  store_name?: string;
  gateway_id?: string;
  gateway_name?: string;
  sub_gateway_id?: string;
  sub_gateway_name?: string;
  currency: string;
  amount: number;
  status: string;
  occurred_at: string;
};

type OrderBalance = {
  id: string; order_id: string; order_number?: string; item_name: string; store_id: string; store_name?: string;
  gross: number; seller_discount: number; marketplace_discount: number; returns: number; commission: number;
  entitlement: number; paid: number; offset: number; remaining: number; overpaid: number; due_at?: string; status: string;
};

type StoreTotal = {
  store_id: string; store_name?: string; opening_payable: number; opening_recoverable: number;
  closing_payable: number; closing_recoverable: number; overdue: number; next_at?: string;
};

type FinanceReport = {
  order_balances: OrderBalance[];
  store_balances: StoreTotal[];
  latest_statement_at?: string;
  latest_import_at?: string;
  generated_at: string;
  trace: FinanceRow[];
};

const movementLabels: Record<string, string> = {
  "order.placed": "ثبت فروش",
  "order.cancelled": "لغو سفارش",
  seller_item_payment: "پرداخت مشتری برای این قلم",
  "payment.succeeded": "پرداخت موفق مشتری",
  "payment.failed": "پرداخت ناموفق مشتری",
  "refund.created": "استرداد",
  "replacement.linked": "تأمین جایگزین",
  receivable: "مطالبه از درگاه",
  statement: "ردیف صورت‌حساب",
  reconciliation: "تطبیق واریز",
  book_entry: "سند دفتر وجوه",
  seller_commission: "کمیسیون فروشگاه",
  internal_commission: "پورسانت داخلی",
  seller_payout: "سند تسویهٔ فروشگاه",
  seller_return_recovery: "وصول برگشتی از فروشگاه",
  seller_commission_collection: "سند وصول کمیسیون",
  internal_commission_payout: "سند پرداخت پورسانت",
  settlement_payment: "پرداخت سند تسویه",
};

const reportStatuses: Record<string, string> = {
  accepted: "ثبت‌شده",
  settled: "تسویه‌شده",
  partial: "تسویهٔ جزئی",
  estimated: "برآورد شده",
  approved: "تأییدشده",
  allocated: "تخصیص‌یافته",
  posted: "ثبت قطعی",
  valid: "معتبر",
  exception: "نیازمند بررسی",
  scheduled: "موعددار", overdue: "معوق", overpaid: "بدهی ناشی از برگشت",
  awaiting_payment: "منتظر پرداخت", awaiting_delivery: "منتظر تحویل", awaiting_gateway_receipt: "منتظر وصول درگاه",
  missing_policy: "دوره تعریف نشده", missing_snapshot: "اطلاعات سفارش ناقص", invalid_policy: "نیازمند بررسی دوره",
};

function movementLabel(kind: string) {
  return movementLabels[kind] ?? "عملیات مالی";
}

function normalizeSearch(value: string) {
  return value.trim().toLowerCase()
    .replace(/[۰-۹]/g, digit => String(digit.charCodeAt(0) - 1776))
    .replace(/[٠-٩]/g, digit => String(digit.charCodeAt(0) - 1632))
    .replace(/[يى]/g, "ی").replace(/ك/g, "ک");
}

export function FinanceReportPage({ embedded = false, storeContext = "" }: { embedded?: boolean; storeContext?: string }) {
  const { surface, authToken } = useWorkspace();
  const seller = surface === "seller";
  const [params, setParams] = useSearchParams();
  const [embeddedOrder, setEmbeddedOrder] = useState("");
  const orderID = embedded ? embeddedOrder : params.get("order") ?? "";
  const filterOrder = (order: string) => {
    if (embedded) setEmbeddedOrder(order);
    else setParams(order ? { order } : {});
  };
  const [period, setPeriod] = useState(30);
  const [search, setSearch] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [kind, setKind] = useState("");
  const [store, setStore] = useState(storeContext);
  const [gateway, setGateway] = useState("");
  const [plan, setPlan] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const validDates = (!from || validISODate(from)) && (!to || validISODate(to));
  const validRange = validDates && (!from || !to || from <= to);
  const endpoint = seller ? "/seller/finance/reports" : "/backoffice/finance/reports";
  const query = useQuery({
    queryKey: ["finance-report", surface, authToken, period, from, to, orderID, storeContext],
    enabled: validRange,
    queryFn: () => {
      const range = new URLSearchParams();
      range.set("from", localStart(from) ?? new Date(Date.now() - period * 24 * 60 * 60 * 1000).toISOString());
      if (to) range.set("to", localStart(addISODays(to, 1))!);
      if (orderID) range.set("order_id", orderID);
      if (storeContext) range.set("store_id", storeContext);
      return apiRequest<FinanceReport>(endpoint + "?" + range, authToken);
    },
    staleTime: 30_000,
  });
  const rows = useMemo(() => {
    const term = normalizeSearch(search);
    return (query.data?.trace ?? [])
      .filter(row => (!kind || row.kind === kind) && (!store || row.store_id === store) &&
        (!gateway || row.gateway_id === gateway) && (!plan || row.sub_gateway_id === plan) &&
        (!statusFilter || row.status === statusFilter) && (!term || [
        row.order_id, row.order_number, row.source_id, row.store_id, row.store_name,
        row.gateway_id, row.gateway_name, row.sub_gateway_id, row.sub_gateway_name, row.reference,
        ...(row.allocations ?? []).flatMap(part => [part.order_id, part.order_number]),
        movementLabel(row.kind),
      ].some(value => value && normalizeSearch(value).includes(term))))
      .sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at));
  }, [query.data, search, kind, store, gateway, plan, statusFilter]);
  const allRows = query.data?.trace ?? [];
  const orderBalances = (query.data?.order_balances ?? []).filter(row => !store || row.store_id === store);
  const totals = (query.data?.store_balances ?? []).filter(row => !store || row.store_id === store);
  const selectedOrderNumber = orderBalances[0]?.order_number || allRows.find(row => row.order_id === orderID)?.order_number;
  const storeOptions = [...new Map([...(query.data?.order_balances ?? []), ...allRows].filter(row => row.store_id).map(row => [row.store_id, row.store_name || "فروشگاه سابق"])).entries()];
  const unique = (key: "kind" | "gateway_id" | "sub_gateway_id" | "status") => [...new Set(allRows.map(row => row[key]).filter((item): item is string => !!item))];
  const sum = (kind: string, direction?: string) => rows.filter(row => row.currency === "IRR" && row.kind === kind && (!direction || row.direction === direction)).reduce((total, row) => total + row.amount, 0);
  const showStatus = (state: string) => <Status value={state} text={reportStatuses[state] ?? labels[state] ?? "نیازمند بررسی"} />;
  return <>
    {!embedded && <PageHeader areaNavigation={false}
      title={seller ? "گردش مالی فروشگاه" : "گزارش مالی"}
      description={seller ? "فروش، کمیسیون و تسویه‌های ثبت‌شدهٔ فروشگاه‌های شما" : "گردش پرداخت، وصول، کمیسیون و تسویه با مرجع هر ردیف"}
    />}
    {validDates && !validRange && <Alert severity="warning">تاریخ شروع نباید پس از تاریخ پایان باشد.</Alert>}
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    {orderID && <Button onClick={() => filterOrder("")}>حذف فیلتر سفارش{selectedOrderNumber && " " + selectedOrderNumber}</Button>}
    {!embedded && (!!totals.length || !!orderBalances.length) && <details className="work-queue finance-seller-report" open={orderID ? true : undefined}>
    <summary>مانده و سررسید اقلام در این بازه</summary>
    {!!totals.length && <DataTable rows={totals.map(row => ({ ...row, id: row.store_id }))} searchable={false} showExport={false}
      columns={[
        { title: "فروشگاه", render: row => row.store_name || "فروشگاه سابق" },
        { title: "طلب ابتدای بازه", render: row => money(row.opening_payable) },
        { title: "طلب پایان بازه", render: row => money(row.closing_payable) },
        { title: "بدهی پایان بازه", render: row => money(row.closing_recoverable) },
        { title: "طلب معوق", render: row => money(row.overdue) },
        { title: "سررسید بعدی", render: row => row.next_at ? dateTime(row.next_at) : "—" },
      ]} />}
    {!!orderBalances.length && <DataTable rows={orderBalances} showExport
      intro={<h2>مانده و موعد هر قلم</h2>}
      rowDetails={row => <dl>
        <dt>فروش پیش از مارکاپ</dt><dd>{money(row.gross)}</dd><dt>تخفیف فروشنده</dt><dd>{money(row.seller_discount)}</dd>
        <dt>تخفیف چریوا</dt><dd>{money(row.marketplace_discount)}</dd><dt>تعدیل برگشت</dt><dd>{money(row.returns)}</dd>
        <dt>کمیسیون ثبت‌شده</dt><dd>{money(row.commission)}</dd><dt>واریز</dt><dd>{money(row.paid)}</dd>
        <dt>تهاتر</dt><dd>{money(row.offset)}</dd><dt>بدهی بابت برگشت</dt><dd>{money(row.overpaid)}</dd>
      </dl>}
      columns={[
        { title: "سفارش", render: row => <Button onClick={() => filterOrder(row.order_id)}>{row.order_number || "شمارهٔ سفارش ثبت نشده"}</Button>, exportValue: row => row.order_number || "شمارهٔ سفارش ثبت نشده" },
        { title: "قلم", render: row => row.item_name }, { title: "فروشگاه", render: row => row.store_name || "فروشگاه سابق" },
        { title: "استحقاق", render: row => money(row.entitlement) }, { title: "تسویه‌شده", render: row => money(row.paid + row.offset) },
        { title: "مانده", render: row => money(row.remaining) }, { title: "موعد", render: row => row.due_at ? dateTime(row.due_at) : "—" },
        { title: "وضعیت", render: row => showStatus(row.status) },
      ]} />}
    </details>}
    <DataTable
      rows={rows}
      filterKey={period + ":" + search}
      searchable={false}
      showExport
      loading={query.isPending && validRange}
      empty={query.isError ? "دریافت گزارش انجام نشد." : "در این بازه ردیف مالی برای نمایش نیست."}
      refresh={() => query.refetch()}
      compactToolbar
      filters={<div className="work-filter-bar">
        <TextField select label="بازهٔ گزارش" value={period} onChange={event => setPeriod(Number(event.target.value))}>
          {[30, 90, 365].map(days => <MenuItem key={days} value={days}>{number(days)} روز اخیر</MenuItem>)}
        </TextField>
        <PersianDateField label="از تاریخ" value={from} onChange={setFrom} />
        <PersianDateField label="تا تاریخ" value={to} onChange={setTo} />
        <TextField label="سفارش، نوع یا مرجع" value={search} onChange={event => setSearch(event.target.value)} />
        {!storeContext && <TextField select label="فروشگاه" value={store} onChange={event => setStore(event.target.value)}>
          <MenuItem value="">همه</MenuItem>{storeOptions.map(([id, name]) => <MenuItem key={id} value={id}>{name}</MenuItem>)}
        </TextField>}
        <TextField select label="نوع گردش" value={kind} onChange={event => setKind(event.target.value)}>
          <MenuItem value="">همه</MenuItem>{unique("kind").map(item => <MenuItem key={item} value={item}>{movementLabel(item)}</MenuItem>)}
        </TextField>
        <details className="finance-report-filters">
          <summary>فیلترهای بیشتر</summary>
          <div className="work-filter-bar">
        {!seller && <><TextField select label="درگاه" value={gateway} onChange={event => { setGateway(event.target.value); setPlan(""); }}>
          <MenuItem value="">همه</MenuItem>{unique("gateway_id").map(item => <MenuItem key={item} value={item}>{allRows.find(row => row.gateway_id === item && row.gateway_name)?.gateway_name || "درگاه سابق"}</MenuItem>)}
        </TextField>
        <TextField select label="زیردرگاه" value={plan} onChange={event => setPlan(event.target.value)}>
          <MenuItem value="">همه</MenuItem>{unique("sub_gateway_id").map(item => <MenuItem key={item} value={item}>{allRows.find(row => row.sub_gateway_id === item && (!gateway || row.gateway_id === gateway) && row.sub_gateway_name)?.sub_gateway_name || "طرح سابق"}</MenuItem>)}
        </TextField></>}
        <TextField select label="وضعیت" value={statusFilter} onChange={event => setStatusFilter(event.target.value)}>
          <MenuItem value="">همه</MenuItem>{unique("status").map(item => <MenuItem key={item} value={item}>{reportStatuses[item] ?? labels[item] ?? item}</MenuItem>)}
        </TextField>
          </div>
        </details>
      </div>}
      intro={query.data && <><h2>تاریخچهٔ پرداخت و واریز</h2>
        <WorkMetrics label="جمع ردیف‌های فیلترشده" items={[
          { title: "کمیسیون ثبت‌شده", value: money(sum("seller_commission")), icon: <AccountBalanceWalletOutlined /> },
          { title: "واریز و تسویهٔ فروشندگان", value: money(sum("settlement_payment", "seller_payout")), icon: <PaymentsOutlined /> },
          { title: seller ? "وجه اقلام پرداخت‌شده" : "وصول تطبیق‌یافته از درگاه", value: money(sum(seller ? "seller_item_payment" : "reconciliation")), icon: <AccountBalanceOutlined /> },
        ]} /><p className="muted">زمان تهیهٔ گزارش {dateTime(query.data.generated_at)}{query.data.latest_import_at && " · آخرین ورود صورت‌حساب " + dateTime(query.data.latest_import_at)}{query.data.latest_statement_at && " · تاریخ آخرین ردیف بانکی " + dateTime(query.data.latest_statement_at)}</p></>}
      rowDetails={row => <>
        {!!row.allocations?.length && <ul>{row.allocations.map((part, index) => <li key={part.order_id + ":" + index}>
          <Button onClick={() => filterOrder(part.order_id)}>{part.order_number || "شمارهٔ سفارش ثبت نشده"}</Button> · {money(part.amount)}{part.offset ? " + تهاتر " + money(part.offset) : ""}
        </li>)}</ul>}
        {!!row.commission_components?.length && <ul>{row.commission_components.map(part => <li key={part.item_id}>{part.name} · {number(part.rate_bps / 100)}٪ · {money(part.amount)}</li>)}</ul>}
        {!row.allocations?.length && !row.commission_components?.length && <p>مرجع ثبت {row.reference || "مرجع بانکی ثبت نشده"}</p>}
      </>}
      columns={[
        { title: "نوع", render: row => row.kind === "reconciliation" && row.status === "cancelled" ? "لغو تطبیق واریز" : row.kind === "settlement_payment" && row.direction
          ? row.direction === "offset" ? "تهاتر" : row.direction === "seller_payout" ? "واریز چریوا به فروشگاه" :
            row.direction === "seller_return_recovery" || row.direction === "seller_commission_collection" ? "دریافت از فروشگاه" : movementLabel(row.kind)
          : movementLabel(row.kind) },
        { title: "تاریخ", render: row => dateTime(row.occurred_at) },
        { title: "سفارش", render: row => row.order_id
          ? <Link to={"/orders/" + encodeURIComponent(row.order_id)}><bdi>{row.order_number || "شمارهٔ سفارش ثبت نشده"}</bdi></Link>
          : "—" },
        { title: "فروشگاه", render: row => <bdi>{row.store_name || (row.store_id ? "فروشگاه سابق" : "—")}</bdi> },
        { title: "مبلغ ثبت‌شده", render: row => row.currency === "IRR" ? money(row.amount)
          : <bdi>{number(row.amount)} {row.currency}</bdi> },
        { title: "وضعیت", render: row => row.status
          ? <Status value={row.status} text={reportStatuses[row.status] ?? labels[row.status] ?? "نیازمند بررسی"} />
          : "—" },
        { title: "موعد برآوردی", render: row => row.expected_at ? dateTime(row.expected_at) : "—" },
        { title: "مرجع", render: row => <bdi>{row.reference || "مرجع بانکی ثبت نشده"}</bdi> },
        { title: "تخصیص به سفارش", exportOnly: true, render: row => (row.allocations ?? []).map(part => (part.order_number || "شمارهٔ سفارش ثبت نشده") + " · " + money(part.amount) + (part.offset ? " + تهاتر " + money(part.offset) : "")).join("، ") },
      ]}
    />
  </>;
}
