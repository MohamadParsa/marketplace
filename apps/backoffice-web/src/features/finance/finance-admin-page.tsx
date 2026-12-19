import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { Link, useSearchParams } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { EditorTabs } from "../../shared/editor-tabs";
import { dateTime, money, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";
import { FinanceForm, type FinanceEditor, type FinanceField, type FormValues, localStart, tehranToday, toRial, validMoney } from "./finance-form";
import { FinanceStatementImport } from "./finance-statement-import";
import { FinanceCommissionProfiles } from "./finance-commission-profiles";

type Option = { id: string; name: string; plans?: Option[] };
type Directory = { stores: Option[]; gateways: Option[]; categories: Option[] };
type FinanceRow = { id: string; [key: string]: unknown };
type SettlementLine = { id: string; source_id: string; source_type?: string; amount: number };
type SettlementDoc = FinanceRow & { lines: SettlementLine[]; version: number };
type OrderBalance = FinanceRow & { item_id: string; order_id: string; gross: number; entitlement: number; available: number; due_at?: string; recovery_available: number; paid: number; offset: number };
type Reconciliation = { receivables?: { receivable: FinanceRow; orders?: Option[]; allocated: number; remaining: number; status: string }[]; statements?: { row: FinanceRow; allocated: number; remaining: number; status: string }[] };

const base = "/backoffice/finance/";
const option = (value: string, label = value) => ({ value, label });
const options = (values: Option[] = []) => values.map(value => option(value.id, value.name));
const field = (key: string, label: string, required = false): FinanceField => ({ key, label, required });
const choice = (key: string, label: string, options: FinanceField["options"], required = true): FinanceField => ({ key, label, options, required });
const amount = (key: string, label: string): FinanceField => ({ key, label, kind: "number" });
const day = (key: string, label: string, required = false): FinanceField => ({ key, label, kind: "date", required });
const toggle = (key: string, label: string): FinanceField => ({ key, label, kind: "boolean" });
const list = (value: string) => value ? value.split(/[،,\s]+/).filter(Boolean) : [];
const numbers = (value: string) => list(value).map(validMoney);
const value = (row: FinanceRow, key: string) => String(row[key] ?? "");
const date = (row: FinanceRow, key: string) => value(row, key) && !value(row, key).startsWith("0001") ? dateTime(value(row, key)) : "—";

const statusNames: Record<string, string> = {
  draft: "پیش‌نویس", approved: "تأییدشده", posted: "ثبت قطعی", reversed: "سند برگشتی", estimated: "برآوردشده",
  partial: "جزئی", settled: "تسویه‌شده", matched: "تطبیق‌شده", unmatched: "تطبیق‌نیافته", exception: "نیازمند بررسی",
  recorded: "ثبت‌شده", valid: "معتبر", duplicate: "تکراری", invalid: "نامعتبر",
};
const status = (row: FinanceRow, key = "status") => <Status value={value(row, key)} text={statusNames[value(row, key)] ?? (value(row, key) || "—")} />;
const paymentKinds: Record<string, string> = { seller_payout: "پرداخت به فروشگاه", seller_commission_collection: "وصول کمیسیون از فروشگاه", internal_commission_payout: "پرداخت پورسانت داخلی", seller_return_recovery: "وصول برگشت از فروشگاه" };
const tabs = [
  ["gateway", "قرارداد درگاه"], ["receivables", "مطالبات درگاه"], ["bank", "صورت‌حساب"],
  ["matches", "مغایرت‌گیری"], ["book", "دفتر وجوه"], ["commission", "پروفایل کمیسیون"], ["stores", "دورهٔ تسویه"], ["settlement", "اسناد تسویه"],
] as const;
const bankTypes = [option("bank", "حساب بانکی"), option("cash", "صندوق"), option("partner", "حساب شریک")];
const workWeek = "۰،۱،۲،۳،۴،۶";
const weekHelp = "۰ یکشنبه، ۱ دوشنبه، ۲ سه‌شنبه، ۳ چهارشنبه، ۴ پنج‌شنبه، ۵ جمعه، ۶ شنبه";
const calendarFields = [
  choice("day_basis", "مبنای شمارش", [option("calendar", "روز تقویمی"), option("working", "روز کاری")]),
  { ...field("working_weekdays", "روزهای کاری"), helper: weekHelp },
  { ...field("holidays", "تعطیلات اختصاصی"), helper: "روزهای میلادی به قالب YYYY-MM-DD را با ویرگول جدا کنید." },
];
function calendarValues(values: FormValues) {
  return { due_day_basis: values.day_basis, working_weekdays: numbers(values.working_weekdays), holidays: list(values.holidays) };
}

function useFinanceData<T>(path: string, token: string, enabled: boolean) {
  return useQuery({ queryKey: ["finance-tools", token, path], queryFn: () => apiRequest<T>(base + path, token), enabled, staleTime: 15_000 });
}

export function FinanceAdminPage() {
  const { authToken, can } = useWorkspace();
  const canRecord = can("finance.record", "finance");
  const canApprove = can("finance.approve", "finance");
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const tab = tabs.find(item => item[0] === params.get("tab"))?.[0] ?? "gateway";
  const [editor, setEditor] = useState<FinanceEditor>();
  const [storeID, setStoreID] = useState("");
  const [notice, setNotice] = useState("");
  const directory = useFinanceData<Directory>("directory", authToken, true);
  const stores = directory.data?.stores ?? [];
  const gateways = directory.data?.gateways ?? [];
  const contracts = useFinanceData<{ contracts?: FinanceRow[] }>("gateway-contracts", authToken, tab === "gateway");
  const receivables = useFinanceData<{ receivables?: FinanceRow[] }>("receivables", authToken, tab === "receivables");
  const statements = useFinanceData<{ rows?: FinanceRow[] }>("statements", authToken, tab === "bank");
  const reconciliation = useFinanceData<Reconciliation>("reconciliation", authToken, tab === "matches");
  const book = useFinanceData<{ accounts?: (FinanceRow & Option)[]; entries?: FinanceRow[]; balances?: { account: FinanceRow; balance: number }[] }>("books", authToken, tab === "book" || tab === "bank");
  const policies = useFinanceData<{ policies?: FinanceRow[] }>("seller-policies", authToken, tab === "stores");
  const settlements = useFinanceData<{ documents?: SettlementDoc[]; payments?: FinanceRow[] }>("settlements", authToken, tab === "settlement");
  const commissionCalculations = useFinanceData<{ calculations?: FinanceRow[] }>("commissions", authToken, tab === "settlement" && !!storeID);
  const orderBalances = useFinanceData<{ order_balances?: OrderBalance[] }>("reports" + (storeID ? "?store_id=" + encodeURIComponent(storeID) : ""), authToken, tab === "settlement" && !!storeID);
  const isPending = { gateway: contracts, receivables, bank: statements, matches: reconciliation, book, commission: directory, stores: policies, settlement: settlements }[tab].isPending;
  const queryError = directory.error ?? { gateway: contracts, receivables, bank: statements, matches: reconciliation, book, commission: directory, stores: policies, settlement: settlements }[tab].error;
  const accountOptions = options(book.data?.accounts);
  const storeName = (id: string) => stores.find(item => item.id === id)?.name ?? id;
  const gatewayName = (id: string) => gateways.find(item => item.id === id)?.name ?? id;
  const refresh = () => Promise.all([
    cache.invalidateQueries({ queryKey: ["finance-tools", authToken] }),
    cache.invalidateQueries({ queryKey: ["finance-report"] }),
  ]);
  const post = async <T,>(path: string, body: unknown) => {
    const result = await apiRequest<T>(base + path, authToken, body);
    await refresh();
    setNotice("اطلاعات مالی ثبت شد.");
    return result;
  };

  function gatewayContract(row?: FinanceRow, selected?: Option) {
    const gatewayID = row ? value(row, "gateway_id") : selected?.id ?? "";
    const gateway = gateways.find(item => item.id === gatewayID);
    const payload = (v: FormValues, key: string) => ({
      ...calendarValues(v), gateway_id: gatewayID, sub_gateway_id: v.sub_gateway_id, name: v.name, currency: "IRR",
      due_days: v.due_days !== "" ? validMoney(v.due_days) : undefined, cutoff_hour: v.cutoff_hour !== "" ? validMoney(v.cutoff_hour) : undefined,
      gateway_fee_bps: validMoney(v.gateway_fee_bps), gateway_fixed_fee: toRial(v.gateway_fixed_fee),
      financing_fee_bps: validMoney(v.financing_fee_bps), financing_fixed_fee: toRial(v.financing_fixed_fee),
      other_deduction_bps: validMoney(v.other_deduction_bps), other_fixed_deduction: toRial(v.other_fixed_deduction),
      settlement_weekdays: numbers(v.settlement_weekdays), settlement_month_days: numbers(v.settlement_month_days),
      month_calendar: v.month_calendar, missing_month_day: v.missing_month_day, holiday_policy: v.holiday_policy,
      fallback_enabled: v.fallback_enabled === "true", time_zone: "Asia/Tehran", replaces_id: row?.id,
      valid_from: localStart(v.valid_from), valid_to: localStart(v.valid_to), idempotency_key: key,
    });
    const initial: FormValues = {
      name: row ? value(row, "name") : (gateway?.name ?? ""),
      sub_gateway_id: row ? value(row, "sub_gateway_id") : "", day_basis: row ? (value(row, "due_day_basis") || "calendar") : "calendar",
      valid_from: row ? "" : tehranToday(), due_days: row ? value(row, "due_days") : "2", cutoff_hour: row ? value(row, "cutoff_hour") : "",
      working_weekdays: row?.working_weekdays ? String(row.working_weekdays) : workWeek, holidays: row ? value(row, "holidays") : "",
      settlement_weekdays: row ? value(row, "settlement_weekdays") : "", settlement_month_days: row ? value(row, "settlement_month_days") : "",
      month_calendar: row && row.month_calendar ? value(row, "month_calendar") : "persian", missing_month_day: row && row.missing_month_day ? value(row, "missing_month_day") : "last_day",
      holiday_policy: row && row.holiday_policy ? value(row, "holiday_policy") : "next_working_day", fallback_enabled: String(!!row?.fallback_enabled),
    };
    for (const key of ["gateway_fee_bps", "financing_fee_bps", "other_deduction_bps"]) initial[key] = row ? value(row, key) : "0";
    for (const key of ["gateway_fixed_fee", "financing_fixed_fee", "other_fixed_deduction"]) initial[key] = row ? String(Number(row[key] ?? 0) / 10) : "0";
    setEditor({
      title: (row ? "نسخهٔ جدید قرارداد " : "قرارداد جدید ") + gatewayName(gatewayID), initial,
      fields: [
        field("name", "نام قرارداد", true),
        ...(row ? [] : [choice("sub_gateway_id", "زیردرگاه", [option("", "قرارداد اصلی درگاه"), ...options(gateway?.plans)], false)]),
        day("valid_from", "شروع اعتبار", true), day("valid_to", "پایان اعتبار"),
        amount("gateway_fee_bps", "کارمزد درگاه (واحد ۰٫۰۱٪)"), amount("gateway_fixed_fee", "کارمزد ثابت (تومان)"),
        amount("financing_fee_bps", "نرخ تأمین مالی (واحد ۰٫۰۱٪)"), amount("financing_fixed_fee", "هزینه ثابت تأمین (تومان)"),
        amount("other_deduction_bps", "نرخ سایر کسورات (واحد ۰٫۰۱٪)"), amount("other_fixed_deduction", "کسورات ثابت (تومان)"),
        amount("due_days", "مهلت N روزه"), amount("cutoff_hour", "ساعت برش"), ...calendarFields,
        { ...field("settlement_weekdays", "روزهای تسویه در هفته"), helper: weekHelp },
        { ...field("settlement_month_days", "تاریخ‌های تسویه در ماه"), helper: "مثلاً ۱۰،۲۵. برای تقویم ماهانه، روزهای هفته را خالی بگذارید." },
        choice("month_calendar", "تقویم ماه", [option("persian", "شمسی"), option("gregorian", "میلادی")]),
        choice("missing_month_day", "روز ناموجود در ماه", [option("last_day", "آخرین روز ماه"), option("skip", "رد کردن آن تاریخ")]),
        choice("holiday_policy", "موعد روی تعطیلی", [option("next_working_day", "انتقال به روز کاری بعد"), option("skip", "رد کردن تاریخ زمان‌بندی")]),
        toggle("fallback_enabled", "طرح بدون قرارداد از قرارداد مادر استفاده کند"),
      ],
      submit: (v, key) => post("gateway-contracts", payload(v, key)),
      preview: async v => {
        const response = await apiRequest<{ expected_at?: string }>(base + "gateway-contracts/preview", authToken, { ...payload(v, "preview"), confirmed_at: new Date().toISOString() });
        return response.expected_at ? "موعد یک پرداخت تأییدشده در همین لحظه " + dateTime(response.expected_at) : "برای این قرارداد موعد تنظیم نشده است.";
      },
    });
  }

  function sellerPolicy(selected: Option, current?: FinanceRow) {
    setEditor({
      title: "دورهٔ تسویهٔ " + selected.name,
      initial: { days: current ? value(current, "days") : "", day_basis: current ? value(current, "day_basis") : "calendar", anchor: current ? value(current, "anchor") : "paid", cycle_mode: current && current.cycle_mode ? value(current, "cycle_mode") : "per_order",
        working_weekdays: current ? value(current, "working_weekdays") : workWeek, holidays: current ? value(current, "holidays") : "",
        valid_from: current ? "" : tehranToday(), require_gateway_receipt: String(!!current?.require_gateway_receipt), move_holiday: String(current ? !!current.move_holiday : true) },
      fields: [day("valid_from", "تاریخ شروع", true), { ...amount("days", "فاصلهٔ تسویه (روز)"), required: true }, ...calendarFields,
        choice("cycle_mode", "نوع دوره", [option("per_order", "N روز پس از مبدأ هر سفارش"), option("batch", "چرخهٔ ثابت N روز تقویمی")]),
        choice("anchor", "مبدأ محاسبه", [option("paid", "پرداخت قطعی سفارش"), option("delivered", "تحویل سفارش")]),
        toggle("require_gateway_receipt", "تسویه پس از وصول درگاه"), toggle("move_holiday", "انتقال موعد تعطیل به روز کاری بعد")],
      submit: v => post("seller-policies", { store_id: selected.id, previous_version: Number(current?.version ?? 0), valid_from: localStart(v.valid_from), days: validMoney(v.days),
        day_basis: v.day_basis, anchor: v.anchor, cycle_mode: v.cycle_mode, working_weekdays: numbers(v.working_weekdays), holidays: list(v.holidays), require_gateway_receipt: v.require_gateway_receipt === "true", move_holiday: v.move_holiday === "true" }),
    });
  }

  function createBookAccount() {
    setEditor({ title: "حساب جدید دفتر وجوه", initial: { kind: "bank" },
      fields: [field("name", "نام حساب", true), choice("kind", "نوع حساب", bankTypes), field("bank_name", "نام بانک"), field("bank_ref", "مرجع حساب"), field("party_id", "شناسهٔ شریک"), field("description", "توضیحات")],
      submit: v => post("books/accounts", { ...v, currency: "IRR" }) });
  }

  function createBookEntry() {
    setEditor({ title: "سند جدید دفتر وجوه",
      initial: { effective_at: tehranToday() },
      fields: [field("entry_type", "نوع سند", true), amount("amount", "مبلغ (تومان)"), day("effective_at", "تاریخ ثبت مالی", true),
        choice("from_account_id", "حساب مبدأ", [option("", "بدون حساب داخلی"), ...accountOptions], false),
        choice("to_account_id", "حساب مقصد", [option("", "بدون حساب داخلی"), ...accountOptions], false),
        field("bank_reference", "مرجع بانکی"), field("description", "شرح")],
      submit: (v, key) => post("books/entries", { ...v, amount: toRial(v.amount), currency: "IRR", effective_at: localStart(v.effective_at), idempotency_key: key }) });
  }

  function bookAction(row: FinanceRow, action: "post" | "reverse" | "adjust") {
    setEditor({ title: action === "post" ? "ثبت قطعی سند" : action === "reverse" ? "ثبت سند برگشت" : "ثبت سند تعدیل",
      fields: [...(action === "adjust" ? [amount("amount", "مبلغ تعدیل (تومان)")] : []), field("reason", "دلیل", action !== "post")],
      submit: (v, key) => post("books/entries/" + encodeURIComponent(row.id) + "/" + action, {
        version: row.version, ...(action === "adjust" ? { amount: toRial(v.amount) } : {}), reason: v.reason, idempotency_key: key,
      }) });
  }

  function settlementDraft(recovery = false) {
    const eligible = (orderBalances.data?.order_balances ?? []).filter(row => row.store_id === storeID &&
      (recovery ? row.recovery_available > 0 : row.due_at && row.available > 0));
    setEditor({ title: (recovery ? "سند وصول برگشتی از " : "سند تسویهٔ ") + storeName(storeID),
      fields: eligible.slice(0, 100).map(row => ({ ...amount(row.item_id, value(row, "item_name") + " · " + (value(row, "order_number") || row.order_id)),
        helper: "سقف قابل تخصیص " + money(recovery ? row.recovery_available : row.available) })),
      submit: (v, key) => post("settlements", { kind: recovery ? "seller_return_recovery" : "seller_payout", party_id: storeID, currency: "IRR", idempotency_key: key,
        lines: eligible.filter(row => toRial(v[row.item_id]) > 0).map(row => ({ source_type: recovery ? "seller_overpayment" : "seller_item",
          source_id: row.item_id, source_amount: recovery ? row.paid + row.offset - row.entitlement : row.entitlement, amount: toRial(v[row.item_id]) })),
      }) });
  }

  const collectibleCommissions = (commissionCalculations.data?.calculations ?? []).flatMap(row => {
    if (row.store_id !== storeID || row.status !== "accepted" || !orderBalances.data?.order_balances?.some(order => order.item_id === row.item_id && order.gross > 0)) return [];
    const amount = Number(row.commission_amount ?? 0);
    const reserved = (settlements.data?.documents ?? []).reduce((total, doc) =>
      total + (doc.lines ?? []).filter(line => line.source_type === "seller_commission" && line.source_id === row.id)
        .reduce((sum, line) => sum + line.amount, 0), 0);
    return amount > reserved ? [{ row, amount, available: amount - reserved }] : [];
  });
  function commissionSettlementDraft() {
    setEditor({ title: "سند وصول کمیسیون " + storeName(storeID),
      fields: collectibleCommissions.slice(0, 100).map(({ row, available }) => ({
        ...amount(row.id, "کمیسیون سفارش " + (orderBalances.data?.order_balances?.find(order => order.item_id === row.item_id)?.order_number ?? value(row, "order_id"))),
        helper: "سقف قابل تخصیص " + money(available),
      })),
      submit: (v, key) => post("settlements", { kind: "seller_commission_collection", party_id: storeID, currency: "IRR", idempotency_key: key,
        lines: collectibleCommissions.filter(({ row }) => toRial(v[row.id]) > 0).map(({ row, amount }) => ({
          source_type: "seller_commission", source_id: row.id, source_amount: amount, amount: toRial(v[row.id]),
        })),
      }),
    });
  }

  function settlementPayment(row: SettlementDoc) {
    const lines = row.lines ?? [];
    const source = (line: SettlementLine) => {
      const match = orderBalances.data?.order_balances?.find(item => item.item_id === line.source_id);
      return match ? value(match, "order_number") || match.order_id : line.source_id;
    };
    setEditor({ title: "ثبت پرداخت یا تهاتر سند", initial: { effective_at: tehranToday() },
      fields: [day("effective_at", "تاریخ واقعی پرداخت", true), field("external_reference", "مرجع بانکی"), field("policy_reference", "مرجع مجوز تهاتر"), toggle("offset_approved", "تهاتر طبق مرجع تأیید شده است"),
        ...lines.flatMap(line => [amount(line.id + "-external", "پرداخت برای " + source(line) + " (تومان)"), amount(line.id + "-offset", "تهاتر برای " + source(line) + " (تومان)")])],
      submit: (v, key) => {
        const allocations = lines.map(line => ({ line_id: line.id, external_amount: toRial(v[line.id + "-external"]), offset_amount: toRial(v[line.id + "-offset"]) }))
          .filter(line => line.external_amount > 0 || line.offset_amount > 0);
        const external = allocations.reduce((sum, line) => sum + line.external_amount, 0);
        const offset = allocations.reduce((sum, line) => sum + line.offset_amount, 0);
        return post("settlements/" + encodeURIComponent(row.id) + "/payments", { version: row.version, effective_at: localStart(v.effective_at), allocations,
          external_amount: external, offset_amount: offset, mode: external && offset ? "mixed" : offset ? "offset" : "external",
          external_reference: v.external_reference, policy_reference: v.policy_reference, offset_approved: v.offset_approved === "true", idempotency_key: key });
      } });
  }

  function matchPayment(row: FinanceRow) {
    const candidates = reconciliation.data?.statements?.filter(item => item.remaining > 0) ?? [];
    const assignable = reconciliation.data?.receivables?.find(item => item.receivable.id === row.id)?.orders ?? [];
    setEditor({ title: "تخصیص وصول بانکی",
      fields: [choice("statement_row_id", "ردیف واریز", candidates.map(item => option(item.row.id, value(item.row, "reference") + " · " + money(item.remaining)))),
        amount("amount", "مبلغ تخصیص (تومان)"), field("reason", "دلیل تطبیق", true),
        ...(assignable.length > 1 ? assignable.map(order => amount("order-" + order.id, "سهم " + order.name + " (تومان)")) : [])],
      submit: (v, key) => post("reconciliation/allocate", { receivable_id: row.id, statement_row_id: v.statement_row_id, amount: toRial(v.amount), reason: v.reason, idempotency_key: key,
        order_shares: assignable.length <= 1 ? undefined : assignable.map(order => ({ order_id: order.id, amount: toRial(v["order-" + order.id]) })).filter(share => share.amount > 0) }) });
  }

  const storeSelector = <TextField select label="فروشگاه" value={storeID} onChange={event => setStoreID(event.target.value)} sx={{ minWidth: 180 }}>
    <MenuItem value="">انتخاب فروشگاه</MenuItem>{stores.map(store => <MenuItem key={store.id} value={store.id}>{store.name}</MenuItem>)}
  </TextField>;

  const content = {
    gateway: <DataTable rows={contracts.data?.contracts ?? []} loading={isPending} refresh={refresh} showExport={false}
      actions={canRecord && gateways.map(gateway => <Button key={gateway.id} onClick={() => gatewayContract(undefined, gateway)}>قرارداد {gateway.name}</Button>)}
      columns={[
        { title: "قرارداد", render: row => value(row, "name") },
        { title: "درگاه", render: row => gatewayName(value(row, "gateway_id")) },
        { title: "زیردرگاه", render: row => gateways.find(item => item.id === value(row, "gateway_id"))?.plans?.find(plan => plan.id === value(row, "sub_gateway_id"))?.name ?? (value(row, "sub_gateway_id") || "درگاه اصلی") },
        { title: "کارمزد", render: row => number(Number(row.gateway_fee_bps) / 100) + "٪ + " + money(Number(row.gateway_fixed_fee)) },
        { title: "نسخه و اعتبار", render: row => <>{number(Number(row.version))} · {date(row, "valid_from")} تا {date(row, "valid_to")}</> },
        { title: "ویرایش", render: row => canRecord && !row.valid_to ? <Button onClick={() => gatewayContract(row)}>نسخهٔ جدید</Button> : "—" },
      ]} />,
    receivables: <DataTable rows={receivables.data?.receivables ?? []} loading={isPending} refresh={refresh} showExport={false}
      columns={[
        { title: "درگاه", render: row => gatewayName(value(row, "gateway_id")) + " " + value(row, "sub_gateway_id") },
        { title: "ناخالص", render: row => money(Number(row.gross_amount)) },
        { title: "کارمزد", render: row => money(Number(row.total_deduction)) },
        { title: "خالص", render: row => money(Number(row.net_amount)) },
        { title: "موعد مورد انتظار", render: row => date(row, "expected_at") },
        { title: "وضعیت", render: row => status(row) },
        { title: "بررسی", render: row => row.status === "exception" && <>{value(row, "exception_reason")} {canRecord && <Button onClick={() => setEditor({ title: "بازمحاسبهٔ برآورد", fields: [], submit: () => post("receivables/" + encodeURIComponent(row.id) + "/reproject", {}) })}>بازمحاسبه</Button>}</> },
      ]} />,
    bank: <><FinanceStatementImport key={authToken} token={authToken} accounts={accountOptions} gateways={options(gateways)} canRecord={canRecord} refresh={refresh} />
      <DataTable rows={statements.data?.rows ?? []} loading={isPending} refresh={refresh} showExport={false} columns={[
        { title: "مرجع بانکی", render: row => value(row, "reference") }, { title: "تاریخ واقعی", render: row => date(row, "effective_at") },
        { title: "جهت", render: row => row.direction === "in" ? "واریز" : "برداشت" }, { title: "مبلغ", render: row => money(Number(row.amount)) }, { title: "وضعیت", render: row => status(row) },
      ]} /></>,
    matches: <><DataTable rows={(reconciliation.data?.receivables ?? []).map(item => ({ ...item.receivable, allocated: item.allocated, remaining: item.remaining, match_status: item.status }))} loading={isPending} refresh={refresh} showExport={false}
      columns={[
        { title: "درگاه و طرح", render: row => gatewayName(value(row, "gateway_id")) + " " + value(row, "sub_gateway_id") },
        { title: "موعد وصول", render: row => date(row, "expected_at") }, { title: "تطبیق‌یافته", render: row => money(Number(row.allocated)) },
        { title: "مانده", render: row => money(Number(row.remaining)) }, { title: "وضعیت", render: row => status(row, "match_status") },
        { title: "تطبیق", render: row => canRecord && Number(row.remaining) > 0 && <Button onClick={() => matchPayment(row)}>انتخاب واریز</Button> },
      ]} />
      <DataTable rows={(reconciliation.data?.statements ?? []).map(item => ({ ...item.row, remaining: item.remaining, match_status: item.status }))} showExport={false} columns={[
        { title: "مرجع واریز", render: row => value(row, "reference") }, { title: "واریز واقعی", render: row => date(row, "effective_at") },
        { title: "وجه تخصیص‌نیافته", render: row => money(Number(row.remaining)) }, { title: "وضعیت", render: row => status(row, "match_status") },
      ]} /></>,
    book: <><DataTable rows={(book.data?.balances ?? []).map(item => ({ ...item.account, balance: item.balance }))} loading={isPending} refresh={refresh} showExport={false}
      actions={canRecord && <Button onClick={createBookAccount}>حساب جدید</Button>}
      columns={[{ title: "حساب", render: row => value(row, "name") }, { title: "ماندهٔ دفتر", render: row => money(Number(row.balance)) }]} />
      <DataTable rows={book.data?.entries ?? []} showExport={false} actions={canRecord && <Button onClick={createBookEntry}>سند جدید</Button>} columns={[
        { title: "نوع سند", render: row => value(row, "entry_type") }, { title: "تاریخ", render: row => date(row, "effective_at") },
        { title: "مبلغ", render: row => money(Number(row.amount)) }, { title: "مرجع", render: row => value(row, "bank_reference") }, { title: "وضعیت", render: row => status(row) },
        { title: "عملیات", render: row => canApprove && (row.status === "draft" ? <Button onClick={() => bookAction(row, "post")}>ثبت قطعی</Button> : row.status === "posted" && <><Button onClick={() => bookAction(row, "reverse")}>برگشت</Button><Button onClick={() => bookAction(row, "adjust")}>تعدیل</Button></>) },
      ]} /></>,
    commission: tab === "commission" && <FinanceCommissionProfiles stores={stores} categories={directory.data?.categories ?? []} />,
    stores: <DataTable rows={(policies.data?.policies ?? []).filter(row => !storeID || row.store_id === storeID)} loading={isPending} refresh={refresh} showExport={false}
      filters={<div className="work-filter-bar">{storeSelector}</div>}
      actions={canRecord && storeID && <Button onClick={() => sellerPolicy(stores.find(item => item.id === storeID) ?? { id: storeID, name: storeID }, policies.data?.policies?.find(row => row.store_id === storeID && !row.valid_to))}>تعریف دوره</Button>}
      columns={[
        { title: "فروشگاه", render: row => storeName(value(row, "store_id")) }, { title: "دوره", render: row => number(Number(row.days)) + (row.day_basis === "working" ? " روز کاری" : " روز تقویمی") },
        { title: "مبدأ", render: row => row.anchor === "delivered" ? "تحویل" : "پرداخت قطعی" },
        { title: "نسخه و اعتبار", render: row => number(Number(row.version)) + " · " + date(row, "valid_from") + " تا " + date(row, "valid_to") },
        { title: "وصول درگاه", render: row => row.require_gateway_receipt ? "شرط تسویه" : "مستقل" },
      ]} />,
    settlement: <><DataTable rows={(settlements.data?.documents ?? []).filter(row => !storeID || row.party_id === storeID)} loading={isPending} refresh={refresh} showExport={false}
      filters={<div className="work-filter-bar">{storeSelector}</div>}
      actions={canRecord && <>
        {!!orderBalances.data?.order_balances?.some(row => row.due_at && row.available > 0) && <Button onClick={() => settlementDraft()}>سند تسویهٔ جدید</Button>}
        {!!orderBalances.data?.order_balances?.some(row => row.recovery_available > 0) && <Button onClick={() => settlementDraft(true)}>سند وصول برگشتی</Button>}
        {!!collectibleCommissions.length && <Button onClick={commissionSettlementDraft}>سند وصول کمیسیون</Button>
        }
      </>}
      rowDetails={row => <ul>{row.lines?.map(line => <li key={line.id}>{line.source_id} · {money(line.amount)}</li>)}</ul>}
      columns={[
        { title: "نوع", render: row => paymentKinds[value(row, "kind")] ?? value(row, "kind") }, { title: "ذی‌نفع", render: row => storeName(value(row, "party_id")) },
        { title: "مبلغ سند", render: row => money(Number(row.total_amount)) }, { title: "مانده", render: row => money(Number(row.remaining_amount)) },
        { title: "وضعیت", render: row => status(row) },
        { title: "عملیات", render: row => row.status === "draft" && canApprove ? <Button onClick={() => setEditor({ title: "تأیید سند تسویه", fields: [], submit: (_, key) => post("settlements/" + encodeURIComponent(row.id) + "/approve", { version: row.version, idempotency_key: key }) })}>تأیید سند</Button>
          : (row.status === "approved" || row.status === "partial") && canRecord && <Button onClick={() => settlementPayment(row)}>ثبت پرداخت</Button> },
      ]} />
      {storeID && <DataTable rows={orderBalances.data?.order_balances ?? []} loading={orderBalances.isPending} showExport={false} columns={[
        { title: "سفارش", render: row => <Link to={"/orders/" + encodeURIComponent(row.order_id)}>{value(row, "order_number") || row.order_id}</Link> },
        { title: "قلم", render: row => value(row, "item_name") }, { title: "قابل تخصیص", render: row => money(row.available) },
        { title: "موعد فروشنده", render: row => date(row, "due_at") },
      ]} />}</>,
  };
  return <>
    <PageHeader title="دفتر و تسویه" description="قرارداد درگاه، صورت‌حساب، تطبیق و تسویهٔ فروشگاه‌ها" />
    {queryError && <Alert severity="error">{queryError.message}</Alert>}
    {notice && <Alert severity="success" onClose={() => setNotice("")}>{notice}</Alert>}
    <EditorTabs contained label="ابزارهای مالی" value={tab} onChange={name => { setParams({ tab: name }); setNotice(""); }}
      panels={tabs.map(([id, label]) => ({ id, label, content: id === tab ? content[id] : null }))} />
    {editor && <FinanceForm editor={editor} close={() => setEditor(undefined)} />}
  </>;
}
