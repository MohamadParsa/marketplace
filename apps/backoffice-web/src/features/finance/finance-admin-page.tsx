import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { AccountBalanceWalletOutlined, AddOutlined, RemoveOutlined } from "@mui/icons-material";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { Link } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { DataTable, Status, WorkMetrics } from "../../shared/components";
import { dateTime, money, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";
import { FinanceForm, type FinanceEditor, type FinanceField, type FormValues, localStart, tehranDate, tehranToday, toRial, validMoney } from "./finance-form";
import { FinanceStatementImport } from "./finance-statement-import";
import { FinanceCommissionProfiles } from "./finance-commission-profiles";
import { FinanceTabs } from "./finance-tabs";

type Option = { id: string; name: string; parent_id?: string; provider?: string; plans?: Option[] };
type Directory = { stores: Option[]; gateways: Option[]; categories: Option[] };
type FinanceRow = { id: string; [key: string]: unknown };
type SettlementLine = { id: string; source_id: string; source_type?: string; amount: number; source_amount: number };
type SettlementDoc = FinanceRow & { lines: SettlementLine[]; version: number };
type SettlementLabel = { order_id?: string; order_number?: string; item_name?: string };
const settlementSourceNames: Record<string, string> = {
  seller_item: "قلم سفارش", seller_overpayment: "برگشت وجه قلم", seller_commission: "کمیسیون فروشگاه",
  internal_commission: "پورسانت داخلی", seller_adjustment: "تعدیل کمیسیون", internal_adjustment: "تعدیل پورسانت",
};
const orderName = (number?: string) => number || "شمارهٔ سفارش ثبت نشده";
const scheduled = (row: FinanceRow) => Date.parse(String(row.valid_from ?? "")) > Date.now();
type OrderBalance = FinanceRow & { item_id: string; order_id: string; gross: number; entitlement: number; available: number; due_at?: string; recovery_available: number; paid: number; offset: number };
type MatchAllocation = { id: string; statement_row_id: string; amount: number; reason: string; cancelled_at?: string; cancel_reason?: string };
type Reconciliation = { receivables?: { receivable: FinanceRow; orders?: Option[]; allocated: number; remaining: number; status: string; allocations: MatchAllocation[] }[]; statements?: { row: FinanceRow; allocated: number; remaining: number; status: string }[] };

const base = "/backoffice/finance/";
const option = (value: string, label = value) => ({ value, label });
const options = (values?: Option[] | null) => (values ?? []).map(value => option(value.id, value.name));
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
  cancelled: "لغوشده", draft: "پیش‌نویس", approved: "تأییدشده", posted: "ثبت قطعی", reversed: "سند برگشتی", estimated: "برآوردشده",
  partial: "جزئی", settled: "تسویه‌شده", matched: "تطبیق‌شده", unmatched: "تطبیق‌نیافته", exception: "نیازمند بررسی",
  imported: "واردشده", recorded: "ثبت‌شده", valid: "معتبر", duplicate: "تکراری", invalid: "نامعتبر",
};
const status = (row: FinanceRow, key = "status") => <Status value={value(row, key)} text={statusNames[value(row, key)] ?? (value(row, key) || "—")} />;
const paymentKinds: Record<string, string> = { seller_payout: "پرداخت به فروشگاه", seller_commission_collection: "وصول کمیسیون از فروشگاه", internal_commission_payout: "پرداخت پورسانت داخلی", seller_return_recovery: "وصول برگشت از فروشگاه" };
export type FinanceTool = "gateway" | "receivables" | "bank" | "matches" | "book" | "accounts" | "commission" | "stores" | "settlement";
const bankTypes = [option("bank", "حساب بانکی"), option("cash", "صندوق"), option("partner", "حساب شریک")];
const workWeek = "۰،۱،۲،۳،۴،۶";
const weekHelp = "۰ یکشنبه، ۱ دوشنبه، ۲ سه‌شنبه، ۳ چهارشنبه، ۴ پنج‌شنبه، ۵ جمعه، ۶ شنبه";
const calendarFields = [
  choice("day_basis", "مبنای شمارش", [option("calendar", "روز تقویمی"), option("working", "روز کاری")]),
  { ...field("working_weekdays", "روزهای کاری"), helper: weekHelp },
  { key: "holidays", label: "تعطیلات اختصاصی", kind: "dates", wide: true } satisfies FinanceField,
];
function calendarValues(values: FormValues) {
  return { due_day_basis: values.day_basis, working_weekdays: numbers(values.working_weekdays), holidays: list(values.holidays) };
}

function useFinanceData<T>(path: string, token: string, enabled: boolean) {
  return useQuery({ queryKey: ["finance-tools", token, path], queryFn: () => apiRequest<T>(base + path, token), enabled, staleTime: 15_000 });
}

export function FinanceAdminPage({ tab, preselectedStore = "" }: { tab: FinanceTool; preselectedStore?: string }) {
  const { authToken, can, role } = useWorkspace();
  const canRecord = can("finance.record", "finance");
  const canApprove = can("finance.approve", "finance");
  const cache = useQueryClient();
  const [editor, setEditor] = useState<FinanceEditor>();
  const [storeID, setStoreID] = useState(preselectedStore);
  const [notice, setNotice] = useState("");
  const directory = useFinanceData<Directory>("directory", authToken, tab !== "book" && tab !== "accounts");
  const stores = directory.data?.stores ?? [];
  const gateways = directory.data?.gateways ?? [];
  const contracts = useFinanceData<{ contracts?: FinanceRow[] }>("gateway-contracts", authToken, tab === "gateway");
  const receivables = useFinanceData<{ receivables?: FinanceRow[] }>("receivables", authToken, tab === "receivables");
  const statements = useFinanceData<{ rows?: FinanceRow[]; batches?: FinanceRow[]; matched_batch_ids?: Record<string, boolean> }>("statements", authToken, tab === "bank");
  const reconciliation = useFinanceData<Reconciliation>("reconciliation", authToken, tab === "matches");
  const book = useFinanceData<{ accounts?: (FinanceRow & Option)[]; entries?: FinanceRow[]; balances?: { account: FinanceRow; balance: number }[] }>("books", authToken, tab === "book" || tab === "accounts" || tab === "bank");
  const policies = useFinanceData<{ policies?: FinanceRow[] }>("seller-policies", authToken, tab === "stores");
  const settlements = useFinanceData<{ documents?: SettlementDoc[]; payments?: FinanceRow[]; source_labels?: Record<string, SettlementLabel>; party_names?: Record<string, string> }>("settlements", authToken, tab === "settlement");
  const commissionCalculations = useFinanceData<{ calculations?: FinanceRow[] }>("commissions", authToken, tab === "settlement" && !!storeID);
  const orderBalances = useFinanceData<{ order_balances?: OrderBalance[] }>("reports" + (storeID ? "?store_id=" + encodeURIComponent(storeID) : ""), authToken, tab === "settlement" && !!storeID);
  const isPending = { gateway: contracts, receivables, bank: statements, matches: reconciliation, book, accounts: book, commission: directory, stores: policies, settlement: settlements }[tab].isPending || (tab === "bank" && book.isPending);
  const queryError = directory.error ?? (tab === "bank" ? book.error : null) ?? { gateway: contracts, receivables, bank: statements, matches: reconciliation, book, accounts: book, commission: directory, stores: policies, settlement: settlements }[tab].error;
  const accountOptions = options(book.data?.accounts?.filter(account => account.active));
  const statementAccounts = options(book.data?.accounts?.filter(account => account.kind === "bank" && account.active && account.currency === "IRR"));
  const storeName = (id: string) => stores.find(item => item.id === id)?.name || (id ? "فروشگاه سابق" : "—");
  const gatewayName = (id: string) => gateways.find(item => item.id === id)?.name || (id ? "درگاه سابق" : "—");
  const planName = (gateway: string, plan: string) => plan
    ? gateways.find(item => item.id === gateway)?.plans?.find(item => item.id === plan)?.name || "طرح سابق"
    : "";
  const gatewayAndPlan = (row: FinanceRow) => [gatewayName(value(row, "gateway_id")),
    planName(value(row, "gateway_id"), value(row, "sub_gateway_id"))].filter(Boolean).join(" · ");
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

  function gatewayContract(row?: FinanceRow, edit = false) {
    const gatewayID = row ? value(row, "gateway_id") : "";
    const planID = row ? value(row, "sub_gateway_id") : "";
    const payload = (v: FormValues, key: string) => ({
      ...calendarValues(v), gateway_id: v.gateway_id, sub_gateway_id: v.sub_gateway_id, name: v.name, currency: "IRR",
      due_days: v.due_days !== "" ? validMoney(v.due_days) : undefined, cutoff_hour: v.cutoff_hour !== "" ? validMoney(v.cutoff_hour) : undefined,
      gateway_fee_bps: validMoney(v.gateway_fee_bps), gateway_fixed_fee: toRial(v.gateway_fixed_fee),
      gateway_min_fee: toRial(v.gateway_min_fee), gateway_max_fee: toRial(v.gateway_max_fee),
      maximum_transaction: toRial(v.maximum_transaction), settlement_mode: v.settlement_mode,
      financing_fee_bps: validMoney(v.financing_fee_bps), financing_fixed_fee: toRial(v.financing_fixed_fee),
      other_deduction_bps: validMoney(v.other_deduction_bps), other_fixed_deduction: toRial(v.other_fixed_deduction),
      settlement_weekdays: numbers(v.settlement_weekdays), settlement_month_days: numbers(v.settlement_month_days),
      month_calendar: v.month_calendar, missing_month_day: v.missing_month_day, holiday_policy: v.holiday_policy,
      fallback_enabled: v.fallback_enabled === "true", time_zone: "Asia/Tehran", replaces_id: edit ? undefined : row?.id,
      edit_id: edit ? row?.id : undefined, expected_version: edit ? row?.version : undefined,
      valid_from: edit && row ? value(row, "valid_from") : localStart(v.valid_from), valid_to: localStart(v.valid_to), idempotency_key: key,
    });
    const initial: FormValues = {
      gateway_id: gatewayID, sub_gateway_id: planID, name: row ? value(row, "name") : "",
      day_basis: row ? (value(row, "due_day_basis") || "calendar") : "calendar",
      valid_from: row ? (edit ? tehranDate(value(row, "valid_from")) : "") : tehranToday(), valid_to: edit && row?.valid_to ? tehranDate(value(row, "valid_to")) : "", due_days: row ? value(row, "due_days") : "2", cutoff_hour: row ? value(row, "cutoff_hour") : "",
      working_weekdays: row?.working_weekdays ? String(row.working_weekdays) : workWeek, holidays: row ? value(row, "holidays") : "",
      settlement_weekdays: row ? value(row, "settlement_weekdays") : "", settlement_month_days: row ? value(row, "settlement_month_days") : "",
      month_calendar: row && row.month_calendar ? value(row, "month_calendar") : "persian", missing_month_day: row && row.missing_month_day ? value(row, "missing_month_day") : "last_day",
      holiday_policy: row && row.holiday_policy ? value(row, "holiday_policy") : "next_working_day", fallback_enabled: String(!!row?.fallback_enabled),
      settlement_mode: row ? value(row, "settlement_mode") : "",
    };
    for (const key of ["gateway_fee_bps", "financing_fee_bps", "other_deduction_bps"]) initial[key] = row ? value(row, key) : "0";
    for (const key of ["gateway_fixed_fee", "gateway_min_fee", "gateway_max_fee", "maximum_transaction", "financing_fixed_fee", "other_fixed_deduction"]) initial[key] = row ? String(Number(row[key] ?? 0) / 10) : "0";
    setEditor({
      title: row ? (edit ? "ویرایش قرارداد زمان‌بندی‌شدهٔ " : "تغییر قرارداد از تاریخ تازه · ") + gatewayName(gatewayID) : "قرارداد جدید درگاه", initial,
      sections: [
      { title: "درگاه و اعتبار", fields: [
        { ...choice("gateway_id", "درگاه", row ? [option(gatewayID, gatewayName(gatewayID))] : options(gateways)), disabled: !!row, clearOnChange: "sub_gateway_id" },
        { ...choice("sub_gateway_id", "زیردرگاه", values => {
          const plans = gateways.find(item => item.id === values.gateway_id)?.plans ?? [];
          const choices = options(plans);
          if (planID && !plans.some(plan => plan.id === planID)) choices.push(option(planID, "طرح سابق"));
          return [option("", "قرارداد اصلی درگاه"), ...choices];
        }, false), disabled: !!row, displayEmpty: true },
        { ...field("name", "نام قرارداد", true), wide: true },
        { ...day("valid_from", "شروع اعتبار", true), disabled: edit }, day("valid_to", "پایان اعتبار"),
      ] },
      { title: "کارمزد و کسورات", fields: [
        amount("gateway_fee_bps", "کارمزد درگاه (واحد ۰٫۰۱٪)"), amount("gateway_fixed_fee", "کارمزد ثابت (تومان)"),
        amount("gateway_min_fee", "کف کارمزد درگاه (تومان)"), amount("gateway_max_fee", "سقف کارمزد درگاه (تومان)"),
        amount("maximum_transaction", "سقف تراکنش (تومان)"),
        amount("financing_fee_bps", "نرخ تأمین مالی (واحد ۰٫۰۱٪)"), amount("financing_fixed_fee", "هزینه ثابت تأمین (تومان)"),
        amount("other_deduction_bps", "نرخ سایر کسورات (واحد ۰٫۰۱٪)"), amount("other_fixed_deduction", "کسورات ثابت (تومان)"),
      ] },
      { title: "زمان‌بندی تسویه", fields: [
        choice("settlement_mode", "نحوهٔ تسویه", [option("", "طبق قرارداد"), option("manual", "تسویهٔ دستی")], false),
        amount("due_days", "فاصلهٔ تسویه (روز)"), amount("cutoff_hour", "ساعت برش"), ...calendarFields,
        { ...field("settlement_weekdays", "روزهای تسویه در هفته"), helper: weekHelp },
        { ...field("settlement_month_days", "تاریخ‌های تسویه در ماه"), helper: "مثلاً ۱۰،۲۵. برای تقویم ماهانه، روزهای هفته را خالی بگذارید." },
        choice("month_calendar", "تقویم ماه", [option("persian", "شمسی"), option("gregorian", "میلادی")]),
        choice("missing_month_day", "روز ناموجود در ماه", [option("last_day", "آخرین روز ماه"), option("skip", "رد کردن آن تاریخ")]),
        choice("holiday_policy", "موعد روی تعطیلی", [option("next_working_day", "انتقال به روز کاری بعد"), option("skip", "رد کردن تاریخ زمان‌بندی")]),
        toggle("fallback_enabled", "طرح بدون قرارداد از قرارداد مادر استفاده کند"),
      ] }],
      submit: (v, key) => post("gateway-contracts", payload(v, key)),
      preview: async v => {
        const response = await apiRequest<{ expected_at?: string }>(base + "gateway-contracts/preview", authToken, { ...payload(v, "preview"), confirmed_at: new Date().toISOString() });
        return response.expected_at ? "موعد یک پرداخت تأییدشده در همین لحظه " + dateTime(response.expected_at) : "برای این قرارداد موعد تنظیم نشده است.";
      },
    });
  }

  function sellerPolicy(selected: Option, current?: FinanceRow, edit = false) {
    setEditor({
      title: "دورهٔ تسویهٔ " + selected.name,
      initial: { days: current ? value(current, "days") : "", day_basis: current ? value(current, "day_basis") : "calendar", anchor: current ? value(current, "anchor") : "paid", cycle_mode: current && current.cycle_mode ? value(current, "cycle_mode") : "per_order",
        working_weekdays: current ? value(current, "working_weekdays") : workWeek, holidays: current ? value(current, "holidays") : "",
        valid_from: current ? (edit ? tehranDate(value(current, "valid_from")) : "") : tehranToday(), require_gateway_receipt: String(!!current?.require_gateway_receipt), move_holiday: String(current ? !!current.move_holiday : true) },
      fields: [{ ...day("valid_from", "تاریخ شروع", true), disabled: edit }, { ...amount("days", "فاصلهٔ تسویه (روز)"), required: true }, ...calendarFields,
        choice("cycle_mode", "نوع دوره", [option("per_order", "N روز پس از مبدأ هر سفارش"), option("batch", "چرخهٔ ثابت N روز تقویمی")]),
        choice("anchor", "مبدأ محاسبه", [option("paid", "پرداخت قطعی سفارش"), option("delivered", "تحویل سفارش")]),
        toggle("require_gateway_receipt", "تسویه پس از وصول درگاه"), toggle("move_holiday", "انتقال موعد تعطیل به روز کاری بعد")],
      submit: v => post("seller-policies", { store_id: selected.id, previous_version: Number(current?.version ?? 0), edit_id: edit ? current?.id : undefined,
        valid_from: edit && current ? value(current, "valid_from") : localStart(v.valid_from), days: validMoney(v.days),
        day_basis: v.day_basis, anchor: v.anchor, cycle_mode: v.cycle_mode, working_weekdays: numbers(v.working_weekdays), holidays: list(v.holidays), require_gateway_receipt: v.require_gateway_receipt === "true", move_holiday: v.move_holiday === "true" }),
    });
  }

  function editBookAccount(row?: FinanceRow) {
    const isBank = (values: FormValues) => (row ? row.kind : values.kind) === "bank";
    setEditor({ title: row ? "ویرایش حساب · " + value(row, "name") : "حساب جدید دفتر وجوه",
      initial: row ? { name: value(row, "name"), bank_name: value(row, "bank_name"), bank_ref: value(row, "bank_ref"),
        iban: value(row, "iban"), card_number: value(row, "card_number"), account_number: value(row, "account_number"),
        description: value(row, "description"), active: String(!!row.active) } : { kind: "bank" },
      fields: [field("name", "نام حساب", true), ...(row ? [] : [choice("kind", "نوع حساب", bankTypes), field("party_id", "شناسهٔ شریک")]),
        field("bank_name", "نام بانک"), field("bank_ref", "مرجع حساب"),
        { ...field("iban", "شماره شبا"), inputDirection: "ltr", showWhen: isBank, helper: "IR و ۲۴ رقم" },
        { ...field("card_number", "شماره کارت"), kind: "number", inputDirection: "ltr", showWhen: isBank, helper: "۱۶ رقم" },
        { ...field("account_number", "شماره‌حساب"), inputDirection: "ltr", showWhen: isBank },
        field("description", "توضیحات"), ...(row ? [toggle("active", "پذیرش اسناد جدید برای این حساب")] : [])],
      submit: v => {
        const { iban, card_number, account_number, ...rest } = v;
        const values = isBank(v) ? { ...rest, iban, card_number, account_number } : rest;
        return row
          ? post("books/accounts/" + encodeURIComponent(row.id) + "/edit", { ...values, active: v.active === "true", version: row.version })
          : post("books/accounts", { ...values, currency: "IRR" });
      } });
  }

  const bookEntryTypes = [
    option("operating_expense", "هزینهٔ عملیاتی سایت"),
    option("fulfillment_expense", "هزینهٔ ارسال و بسته‌بندی سایت"),
    option("tax_expense", "مالیات سایت"),
    option("other_site_income", "درآمد جانبی سایت"),
    option("transfer", "انتقال وجه بین حساب‌ها"),
    option("other", "سایر گردش وجوه"),
  ];
  const bookEntryTypeName = (type: string) => bookEntryTypes.find(item => item.value === type)?.label ?? ({
    reversal: "برگشت سند", adjustment: "تعدیل سند",
  } as Record<string, string>)[type] ?? type;

  function editBookEntry(row?: FinanceRow) {
    const accounts = row ? options(book.data?.accounts?.filter(account => account.active || account.id === row.from_account_id || account.id === row.to_account_id)) : accountOptions;
    const previousType = row ? value(row, "entry_type") : "";
    const types = previousType && !bookEntryTypes.some(item => item.value === previousType)
      ? [...bookEntryTypes, option(previousType, previousType)]
      : bookEntryTypes;
    setEditor({ title: row ? "ویرایش پیش‌نویس سند دفتر" : "سند جدید دفتر وجوه",
      initial: row ? { entry_type: value(row, "entry_type"), amount: String(Number(row.amount) / 10), effective_at: tehranDate(value(row, "effective_at")),
        from_account_id: value(row, "from_account_id"), to_account_id: value(row, "to_account_id"), bank_reference: value(row, "bank_reference"),
        description: value(row, "description") } : { effective_at: tehranToday() },
      fields: [{ ...choice("entry_type", "نوع سند", types), helper: "برای هزینه فقط مبدأ و برای درآمد جانبی فقط مقصد را انتخاب کنید." }, amount("amount", "مبلغ (تومان)"), day("effective_at", "تاریخ ثبت مالی", true),
        { ...field("custom_entry_type", "عنوان دلخواه سند"), showWhen: v => v.entry_type === "other" },
        choice("from_account_id", "حساب مبدأ", [option("", "بدون حساب داخلی"), ...accounts], false),
        choice("to_account_id", "حساب مقصد", [option("", "بدون حساب داخلی"), ...accounts], false),
        field("bank_reference", "مرجع بانکی"), field("description", "شرح")],
      submit: (v, key) => {
        if (["operating_expense", "fulfillment_expense", "tax_expense"].includes(v.entry_type) && (!v.from_account_id || v.to_account_id)) {
          throw new Error("برای هزینهٔ سایت فقط حساب مبدأ را انتخاب کنید.");
        }
        if (v.entry_type === "other_site_income" && (v.from_account_id || !v.to_account_id)) {
          throw new Error("برای درآمد جانبی فقط حساب مقصد را انتخاب کنید.");
        }
        const { custom_entry_type, ...form } = v;
        return post(row ? "books/entries/" + encodeURIComponent(row.id) + "/edit" : "books/entries", {
          ...form,
          entry_type: form.entry_type === "other" ? custom_entry_type?.trim() || "other" : form.entry_type,
          amount: row && form.amount === String(Number(row.amount) / 10) ? Number(row.amount) : toRial(form.amount),
          currency: "IRR", effective_at: localStart(v.effective_at), idempotency_key: key,
          ...(row ? { version: row.version } : {}),
        });
      } });
  }

  function cancelDraft(row: FinanceRow, domain: "books/entries" | "settlements") {
    setEditor({ title: "لغو پیش‌نویس", submitLabel: "تأیید لغو", destructive: true, fields: [{ ...field("reason", "دلیل لغو", true), kind: "multiline" }],
      submit: v => post(domain + "/" + encodeURIComponent(row.id) + "/cancel", { version: row.version, reason: v.reason }) });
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
      (recovery ? row.recovery_available > 0 : row.available > 0));
    setEditor({ title: (recovery ? "سند وصول برگشتی از " : "سند تسویهٔ ") + storeName(storeID),
      fields: eligible.slice(0, 100).map(row => ({ ...amount(row.item_id, value(row, "item_name") + " · " + orderName(value(row, "order_number"))),
        helper: "سقف قابل تخصیص " + money(recovery ? row.recovery_available : row.available) +
          (recovery ? "" : row.due_at ? " · موعد " + dateTime(row.due_at) : " · بدون موعد تسویه") })),
      submit: (v, key) => post("settlements", { kind: recovery ? "seller_return_recovery" : "seller_payout", party_id: storeID, currency: "IRR", idempotency_key: key,
        lines: eligible.filter(row => toRial(v[row.item_id]) > 0).map(row => ({ source_type: recovery ? "seller_overpayment" : "seller_item",
          source_id: row.item_id, source_amount: recovery ? row.paid + row.offset - row.entitlement : row.entitlement, amount: toRial(v[row.item_id]) })),
      }) });
  }

  const collectibleCommissions = (commissionCalculations.data?.calculations ?? []).flatMap(row => {
    if (row.store_id !== storeID || row.status !== "accepted" || !orderBalances.data?.order_balances?.some(order => order.item_id === row.item_id && order.gross > 0)) return [];
    const amount = Number(row.commission_amount ?? 0);
    const reserved = (settlements.data?.documents ?? []).reduce((total, doc) =>
      total + (doc.status === "cancelled" ? [] : doc.lines ?? []).filter(line => line.source_type === "seller_commission" && line.source_id === row.id)
        .reduce((sum, line) => sum + line.amount, 0), 0);
    return amount > reserved ? [{ row, amount, available: amount - reserved }] : [];
  });
  function commissionSettlementDraft() {
    setEditor({ title: "سند وصول کمیسیون " + storeName(storeID),
      fields: collectibleCommissions.slice(0, 100).map(({ row, available }) => ({
        ...amount(row.id, "کمیسیون · " + orderName(value(orderBalances.data?.order_balances?.find(order => order.item_id === row.item_id) ?? { id: "" }, "order_number"))),
        helper: "سقف قابل تخصیص " + money(available),
      })),
      submit: (v, key) => post("settlements", { kind: "seller_commission_collection", party_id: storeID, currency: "IRR", idempotency_key: key,
        lines: collectibleCommissions.filter(({ row }) => toRial(v[row.id]) > 0).map(({ row, amount }) => ({
          source_type: "seller_commission", source_id: row.id, source_amount: amount, amount: toRial(v[row.id]),
        })),
      }),
    });
  }

  function settlementLineName(line: SettlementLine) {
    const source = settlements.data?.source_labels?.[(line.source_type ?? "") + ":" + line.source_id];
    return [source?.item_name || settlementSourceNames[line.source_type ?? ""] || "قلم سند", source?.order_number].filter(Boolean).join(" · ");
  }

  function editSettlementDraft(row: SettlementDoc) {
    setEditor({ title: "ویرایش اقلام پیش‌نویس تسویه",
      initial: Object.fromEntries(row.lines.map(line => [line.id, String(line.amount / 10)])),
      fields: row.lines.map(line => ({ ...amount(line.id, settlementLineName(line)),
        helper: "مبلغ به تومان. صفر یعنی برداشتن قلم از پیش‌نویس." })),
      submit: v => post("settlements/" + encodeURIComponent(row.id) + "/edit", {
        version: row.version, amounts: Object.fromEntries(row.lines.map(line => [line.id, v[line.id] === String(line.amount / 10) ? line.amount : toRial(v[line.id])])),
      }),
    });
  }

  function cancelImport(row: FinanceRow) {
    setEditor({ title: "لغو ورود فایل · " + (value(row, "file_name") || "صورت‌حساب"), submitLabel: "تأیید لغو ورود", destructive: true,
      fields: [{ ...field("reason", "دلیل لغو ورود", true), kind: "multiline" }],
      submit: v => post("statements/batches/" + encodeURIComponent(row.id) + "/cancel", { reason: v.reason }),
    });
  }

  function settlementPayment(row: SettlementDoc) {
    const lines = row.lines ?? [];
    setEditor({ title: "ثبت پرداخت یا تهاتر سند", initial: { effective_at: tehranToday() },
      fields: [day("effective_at", "تاریخ واقعی پرداخت", true), field("external_reference", "مرجع بانکی"), field("policy_reference", "مرجع مجوز تهاتر"), toggle("offset_approved", "تهاتر طبق مرجع تأیید شده است"),
        ...lines.flatMap(line => [amount(line.id + "-external", "پرداخت برای " + settlementLineName(line) + " (تومان)"), amount(line.id + "-offset", "تهاتر برای " + settlementLineName(line) + " (تومان)")])],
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

  function cancelMatch(allocation: MatchAllocation) {
    setEditor({ title: "لغو تطبیق " + money(allocation.amount), submitLabel: "تأیید لغو تطبیق", destructive: true, fields: [{ ...field("reason", "دلیل لغو تطبیق", true), kind: "multiline" }],
      submit: v => post("reconciliation/allocations/" + encodeURIComponent(allocation.id) + "/cancel", { reason: v.reason }),
    });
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

  const rialTotal = (rows: FinanceRow[], key: string, matches = (_row: FinanceRow) => true) =>
    rows.filter(row => row.currency === "IRR" && matches(row)).reduce((sum, row) => sum + Number(row[key] ?? 0), 0);
  const statementRows = (statements.data?.rows ?? []).filter(row => row.source_type !== "provider_transaction");
  const transactionRows = (statements.data?.rows ?? []).filter(row => row.source_type === "provider_transaction");
  const zibal = gateways.find(gateway => gateway.provider === "zibal");
  const receiveRows = receivables.data?.receivables ?? [];
  const documentRows = (settlements.data?.documents ?? []).filter(row => !storeID || row.party_id === storeID);
  const bankBalances = book.data?.balances ?? [];
  const metrics = (entries: [string, number][]) => <WorkMetrics label="خلاصهٔ مبالغ ریالی" items={entries.map(([title, total], index) => ({
    title, value: money(total), icon: index === 0 ? <AccountBalanceWalletOutlined /> : index === 1 ? <AddOutlined /> : <RemoveOutlined />,
  }))} />;
  const amountSummary = !isPending && !queryError && (tab === "book" ? metrics([
    ["ماندهٔ حساب‌های بانکی", bankBalances.filter(row => row.account.kind === "bank" && row.account.currency === "IRR").reduce((total, row) => total + row.balance, 0)],
    ["ماندهٔ صندوق‌ها", bankBalances.filter(row => row.account.kind === "cash" && row.account.currency === "IRR").reduce((total, row) => total + row.balance, 0)],
  ]) : tab === "receivables" ? metrics([
    ["پرداخت ناخالص مشتریان", rialTotal(receiveRows, "gross_amount", row => row.status !== "exception")],
    ["کسورات برآوردشده", rialTotal(receiveRows, "total_deduction", row => row.status !== "exception")],
    ["خالص مورد انتظار از درگاه", rialTotal(receiveRows, "net_amount", row => row.status !== "exception")],
  ]) : tab === "matches" ? metrics([
    ["وصول تطبیق‌یافته", (reconciliation.data?.receivables ?? []).filter(row => row.receivable.currency === "IRR").reduce((sum, row) => sum + row.allocated, 0)],
    ["ماندهٔ وصول تطبیق‌نیافته", (reconciliation.data?.receivables ?? []).filter(row => row.receivable.currency === "IRR").reduce((sum, row) => sum + row.remaining, 0)],
    ["وجه بانکی تخصیص‌نیافته", (reconciliation.data?.statements ?? []).filter(row => row.row.currency === "IRR").reduce((sum, row) => sum + row.remaining, 0)],
  ]) : tab === "settlement" ? metrics([
    ["جمع اسناد پرداخت به فروشندگان", rialTotal(documentRows, "total_amount", row => row.kind === "seller_payout")],
    ["تسویه‌شده از این اسناد", rialTotal(documentRows, "paid_amount", row => row.kind === "seller_payout")],
    ["ماندهٔ اسناد تسویه", rialTotal(documentRows, "remaining_amount", row => row.kind === "seller_payout")],
  ]) : null);
  const content = {
    gateway: <DataTable rows={contracts.data?.contracts ?? []} loading={isPending} refresh={refresh} showExport={false}
      rowDetails={row => <dl>
        <dt>کف کارمزد</dt><dd>{Number(row.gateway_min_fee) > 0 ? money(Number(row.gateway_min_fee)) : "—"}</dd>
        <dt>سقف کارمزد</dt><dd>{Number(row.gateway_max_fee) > 0 ? money(Number(row.gateway_max_fee)) : "—"}</dd>
        <dt>سقف تراکنش</dt><dd>{Number(row.maximum_transaction) > 0 ? money(Number(row.maximum_transaction)) : "—"}</dd>
        <dt>نحوهٔ تسویه</dt><dd>{row.settlement_mode === "manual" ? "دستی" : "طبق قرارداد"}</dd>
      </dl>}
      actions={canRecord && <Button variant="contained" startIcon={<AddOutlined />} disabled={directory.isPending || !gateways.length} onClick={() => gatewayContract()}>قرارداد جدید</Button>}
      columns={[
        { title: "قرارداد", render: row => value(row, "name") },
        { title: "درگاه", render: row => gatewayName(value(row, "gateway_id")) },
        { title: "زیردرگاه", render: row => planName(value(row, "gateway_id"), value(row, "sub_gateway_id")) || "درگاه اصلی" },
        { title: "کارمزد", render: row => number(Number(row.gateway_fee_bps) / 100) + "٪" + (Number(row.gateway_fixed_fee) > 0 ? " + " + money(Number(row.gateway_fixed_fee)) : "") },
        { title: "نسخه و اعتبار", render: row => <>{number(Number(row.version))} · {date(row, "valid_from")} تا {date(row, "valid_to")}</> },
        { title: "عملیات", render: row => canRecord && (scheduled(row) || !row.valid_to) ?
          <Button onClick={() => gatewayContract(row, scheduled(row))}>{scheduled(row) ? "ویرایش قرارداد زمان‌بندی‌شده" : "تغییر قرارداد از تاریخ…"}</Button> : "—" },
      ]} />,
    receivables: <DataTable rows={receivables.data?.receivables ?? []} loading={isPending} refresh={refresh} showExport={false}
      columns={[
        { title: "درگاه", render: row => gatewayAndPlan(row) },
        { title: "ناخالص", render: row => money(Number(row.gross_amount)) },
        { title: "کارمزد", render: row => money(Number(row.total_deduction)) },
        { title: "خالص", render: row => money(Number(row.net_amount)) },
        { title: "موعد مورد انتظار", render: row => date(row, "expected_at") },
        { title: "وضعیت", render: row => status(row) },
        { title: "بررسی", render: row => row.status === "exception" && <>{value(row, "exception_reason")} {canRecord && <Button onClick={() => setEditor({ title: "بازمحاسبهٔ برآورد", fields: [], submit: () => post("receivables/" + encodeURIComponent(row.id) + "/reproject", {}) })}>بازمحاسبه</Button>}</> },
      ]} />,
    bank: <FinanceTabs label="ورود صورت‌حساب و گزارش تراکنش" views={[
      { id: "statement", label: "صورت‌حساب واریز", content: <>
      {!isPending && !queryError && metrics([
        ["جمع واریزهای ثبت‌شده", rialTotal(statementRows, "amount", row => row.status === "valid" && row.direction === "in")],
        ["جمع برداشت‌های ثبت‌شده", rialTotal(statementRows, "amount", row => row.status === "valid" && row.direction === "out")],
        ["خالص گردش صورت‌حساب", rialTotal(statementRows, "amount", row => row.status === "valid" && row.direction === "in") - rialTotal(statementRows, "amount", row => row.status === "valid" && row.direction === "out")],
      ])}
      <FinanceStatementImport key={authToken} token={authToken} accounts={statementAccounts} gateways={options(gateways)} canRecord={canRecord} refresh={refresh} />
      <DataTable rows={statementRows} loading={isPending} refresh={refresh} showExport={false} columns={[
        { title: "مرجع بانکی", render: row => value(row, "reference") }, { title: "تاریخ واقعی", render: row => date(row, "effective_at") },
        { title: "جهت", render: row => row.direction === "in" ? "واریز" : "برداشت" }, { title: "مبلغ", render: row => money(Number(row.amount)) }, { title: "وضعیت", render: row => status(row) },
      ]} /></> },
      { id: "zibal", label: "تراکنش‌های زیبال", content: <>
        {zibal ? <FinanceStatementImport key={authToken + zibal.id} token={authToken} zibal={option(zibal.id, zibal.name)} accounts={[]} gateways={[]} canRecord={canRecord} refresh={refresh} />
          : directory.isSuccess && <Alert severity="info">برای ورود فایل، ابتدا اتصال زیبال را در تنظیمات درگاه‌ها تعریف کنید.</Alert>}
        <DataTable rows={transactionRows} loading={isPending} refresh={refresh} showExport={false} columns={[
          { title: "شماره تراکنش", render: row => value(row, "external_id") },
          { title: "شناسهٔ سفارش", render: row => value(row, "order_reference") || "—" },
          { title: "تاریخ پرداخت", render: row => date(row, "effective_at") },
          { title: "مبلغ سفارش", render: row => money(Number(row.amount)) },
          { title: "کارمزد زیبال", render: row => money(Number(row.gateway_fee ?? 0)) },
          { title: "کارمزد شبکه پرداخت", render: row => money(Number(row.network_fee ?? 0)) },
          { title: "کد مرجع", render: row => value(row, "reference") },
          { title: "وضعیت", render: row => status(row) },
        ]} />
      </> },
      { id: "history", label: "سابقهٔ فایل‌ها", content: <DataTable rows={statements.data?.batches ?? []}
        loading={isPending} refresh={refresh} showExport={false} columns={[
          { title: "فایل", render: row => value(row, "file_name") || "فایل صورت‌حساب" },
          { title: "نوع فایل", render: row => row.source_type === "provider_transaction" ? "گزارش زیبال" : "صورت‌حساب واریز" },
          { title: "زمان ورود", render: row => date(row, "created_at") },
          { title: "تعداد ردیف معتبر", render: row => number(Number(row.imported_count)) },
          { title: "وضعیت", render: row => status(row) },
          { title: "عملیات", render: row => statements.data?.matched_batch_ids?.[row.id] ? "دارای ردیف تطبیق‌یافته"
            : canRecord && row.status === "imported" && <Button color="error" onClick={() => cancelImport(row)}>لغو ورود فایل</Button> },
        ]} /> },
    ]} />,
    matches: <FinanceTabs label="تطبیق وصول" views={[
      { id: "receivables", label: "مطالبات درگاه", content: <DataTable rows={(reconciliation.data?.receivables ?? []).map(item => ({ ...item.receivable, allocated: item.allocated, remaining: item.remaining, match_status: item.status, allocations: item.allocations }))} loading={isPending} refresh={refresh} showExport={false}
      rowDetails={row => row.allocations?.length ? <ul>{row.allocations.map(allocation => {
        const statement = reconciliation.data?.statements?.find(item => item.row.id === allocation.statement_row_id)?.row;
        return <li key={allocation.id}>
          {statement ? value(statement, "reference") : "ردیف واریز سابق"} · {money(allocation.amount)} · {allocation.reason}
          {allocation.cancelled_at ? <small>{"لغوشده · " + (allocation.cancel_reason ?? "")}</small>
            : canApprove && <Button color="error" onClick={() => cancelMatch(allocation)}>لغو تطبیق</Button>}
        </li>;
      })}</ul> : <p>هنوز واریزی به این مطالبه تخصیص نیافته است.</p>}
      columns={[
        { title: "درگاه و طرح", render: row => gatewayAndPlan(row) },
        { title: "موعد وصول", render: row => date(row, "expected_at") }, { title: "تطبیق‌یافته", render: row => money(Number(row.allocated)) },
        { title: "مانده", render: row => money(Number(row.remaining)) }, { title: "وضعیت", render: row => status(row, "match_status") },
        { title: "تطبیق", render: row => canRecord && Number(row.remaining) > 0 && <Button onClick={() => matchPayment(row)}>انتخاب واریز</Button> },
      ]} /> },
      { id: "deposits", label: "واریزهای ثبت‌شده", content: <DataTable rows={(reconciliation.data?.statements ?? []).map(item => ({ ...item.row, remaining: item.remaining, match_status: item.status }))} loading={isPending} refresh={refresh} showExport={false} columns={[
        { title: "مرجع واریز", render: row => value(row, "reference") }, { title: "واریز واقعی", render: row => date(row, "effective_at") },
        { title: "وجه تخصیص‌نیافته", render: row => money(Number(row.remaining)) }, { title: "وضعیت", render: row => status(row, "match_status") },
      ]} /> },
    ]} />,
    accounts: <DataTable rows={book.data?.accounts ?? []} loading={isPending} refresh={refresh} showExport={false}
      actions={canRecord && <Button variant="contained" onClick={() => editBookAccount()}>حساب جدید</Button>}
      columns={[
        { title: "حساب", render: row => row.name },
        { title: "نوع", render: row => bankTypes.find(type => type.value === row.kind)?.label ?? "—" },
        { title: "بانک", render: row => value(row, "bank_name") || "—" },
        { title: "وضعیت", render: row => row.active ? "فعال" : "غیرفعال" },
        { title: "عملیات", render: row => canRecord && <Button onClick={() => editBookAccount(row)}>ویرایش حساب</Button> },
      ]} />,
    book: <FinanceTabs label="دفتر وجوه" views={[
      { id: "documents", label: "اسناد دفتر", content: <DataTable rows={book.data?.entries ?? []} loading={isPending} refresh={refresh} showExport={false}
        actions={canRecord && <Button variant="contained" startIcon={<AddOutlined />} disabled={!accountOptions.length} onClick={() => editBookEntry()}>سند جدید</Button>} columns={[
        { title: "نوع سند", render: row => bookEntryTypeName(value(row, "entry_type")) }, { title: "تاریخ", render: row => date(row, "effective_at") },
        { title: "مبلغ", render: row => money(Number(row.amount)) }, { title: "مرجع", render: row => value(row, "bank_reference") }, { title: "وضعیت", render: row => status(row) },
        { title: "عملیات", render: row => row.status === "draft" ? <div className="work-heading-actions">
          {canRecord && <><Button onClick={() => editBookEntry(row)}>ویرایش</Button><Button color="error" onClick={() => cancelDraft(row, "books/entries")}>لغو پیش‌نویس</Button></>}
          {canApprove && <Button onClick={() => bookAction(row, "post")}>ثبت قطعی</Button>}
        </div> : canApprove && row.status === "posted" && <><Button onClick={() => bookAction(row, "reverse")}>برگشت</Button><Button onClick={() => bookAction(row, "adjust")}>تعدیل</Button></> },
      ]} /> },
      { id: "balances", label: "ماندهٔ حساب‌ها", content: <DataTable rows={(book.data?.balances ?? []).map(item => ({ ...item.account, balance: item.balance }))} loading={isPending} refresh={refresh} showExport={false}
        columns={[{ title: "حساب", render: row => value(row, "name") }, { title: "ماندهٔ دفتر", render: row => money(Number(row.balance)) }]} /> },
    ]} />,
    commission: tab === "commission" && <FinanceCommissionProfiles stores={stores} categories={directory.data?.categories ?? []} />,
    stores: <><Alert severity="info" action={role === "super-admin" && <Button component={Link} to="/commerce-settings?tab=integrations&service=bale" size="small">تنظیم گروه بله</Button>}>
      یادآوری از طریق رویداد «موعد تسویهٔ فروشندگان» در گروه بله انجام می‌شود.
    </Alert><DataTable rows={(policies.data?.policies ?? []).filter(row => !storeID || row.store_id === storeID)} loading={isPending} refresh={refresh} showExport={false}
      filters={<div className="work-filter-bar">{storeSelector}</div>}
      actions={canRecord && <Button variant="contained" startIcon={<AddOutlined />} disabled={!storeID} onClick={() => sellerPolicy(stores.find(item => item.id === storeID) ?? { id: storeID, name: storeName(storeID) }, policies.data?.policies?.find(row => row.store_id === storeID && !row.valid_to))}>تعریف دوره</Button>}
      columns={[
        { title: "فروشگاه", render: row => storeName(value(row, "store_id")) }, { title: "دوره", render: row => number(Number(row.days)) + (row.day_basis === "working" ? " روز کاری" : " روز تقویمی") },
        { title: "مبدأ", render: row => row.anchor === "delivered" ? "تحویل" : "پرداخت قطعی" },
        { title: "نسخه و اعتبار", render: row => number(Number(row.version)) + " · " + date(row, "valid_from") + " تا " + date(row, "valid_to") },
        { title: "وصول درگاه", render: row => row.require_gateway_receipt ? "شرط تسویه" : "مستقل" },
        { title: "عملیات", render: row => canRecord && !row.valid_to && <Button onClick={() => {
          const id = value(row, "store_id");
          sellerPolicy({ id, name: storeName(id) }, row, scheduled(row));
        }}>{scheduled(row) ? "ویرایش دورهٔ زمان‌بندی‌شده" : "تغییر دوره از تاریخ…"}</Button> },
      ]} /></>,
    settlement: <><DataTable rows={documentRows} loading={isPending} refresh={refresh} showExport={false}
      filters={<div className="work-filter-bar">{storeSelector}</div>}
      actions={canRecord && <>
        {!!orderBalances.data?.order_balances?.some(row => row.available > 0) && <Button onClick={() => settlementDraft()}>سند تسویهٔ جدید</Button>}
        {!!orderBalances.data?.order_balances?.some(row => row.recovery_available > 0) && <Button onClick={() => settlementDraft(true)}>سند وصول برگشتی</Button>}
        {!!collectibleCommissions.length && <Button onClick={commissionSettlementDraft}>سند وصول کمیسیون</Button>
        }
      </>}
      rowDetails={row => <ul>{row.lines?.map(line => {
        const source = settlements.data?.source_labels?.[(line.source_type ?? "") + ":" + line.source_id];
        const label = settlementSourceNames[line.source_type ?? ""] ?? "قلم سند";
        return <li key={line.id}>{label}{source?.item_name && " · " + source.item_name}
          {source?.order_id && <> · <Link to={"/orders/" + encodeURIComponent(source.order_id)}>{orderName(source.order_number)}</Link></>}
          {" · " + money(line.amount)}</li>;
      })}</ul>}
      columns={[
        { title: "نوع", render: row => paymentKinds[value(row, "kind")] ?? value(row, "kind") }, { title: "ذی‌نفع", render: row => {
          const person = row.kind === "internal_commission_payout";
          const id = value(row, "party_id");
          return settlements.data?.party_names?.[(person ? "person:" : "store:") + id] ||
            (person ? "ذی‌نفع داخلی" : storeName(id));
        } },
        { title: "مبلغ سند", render: row => money(Number(row.total_amount)) }, { title: "مانده", render: row => money(Number(row.remaining_amount)) },
        { title: "وضعیت", render: row => status(row) },
        { title: "عملیات", render: row => row.status === "draft" ? <div className="work-heading-actions">
          {canRecord && <><Button onClick={() => editSettlementDraft(row)}>ویرایش</Button><Button color="error" onClick={() => cancelDraft(row, "settlements")}>لغو پیش‌نویس</Button></>}
          {canApprove && <Button onClick={() => setEditor({ title: "تأیید سند تسویه", fields: [], submit: (_, key) => post("settlements/" + encodeURIComponent(row.id) + "/approve", { version: row.version, idempotency_key: key }) })}>تأیید سند</Button>}
        </div>
          : (row.status === "approved" || row.status === "partial") && canRecord && <Button onClick={() => settlementPayment(row)}>ثبت پرداخت</Button> },
      ]} />
      {storeID && <DataTable rows={orderBalances.data?.order_balances ?? []} loading={orderBalances.isPending} showExport={false} columns={[
        { title: "سفارش", render: row => <Link to={"/orders/" + encodeURIComponent(row.order_id)}>{orderName(value(row, "order_number"))}</Link> },
        { title: "قلم", render: row => value(row, "item_name") }, { title: "قابل تخصیص", render: row => money(row.available) },
        { title: "موعد فروشنده", render: row => date(row, "due_at") },
      ]} />}</>,
  };
  return <>
    {queryError && <Alert severity="error">{queryError.message}</Alert>}
    {notice && <Alert severity="success" onClose={() => setNotice("")}>{notice}</Alert>}
    {amountSummary}
    {content[tab]}
    {editor && <FinanceForm editor={editor} close={() => setEditor(undefined)} />}
  </>;
}
