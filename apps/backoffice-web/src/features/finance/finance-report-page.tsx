import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Alert, MenuItem, TextField } from "@mui/material";
import { Link } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { dateTime, labels, money, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";

type FinanceRow = {
  id: string;
  kind: string;
  source_id: string;
  order_id?: string;
  order_number?: string;
  store_id?: string;
  store_name?: string;
  gateway_id?: string;
  sub_gateway_id?: string;
  currency: string;
  amount: number;
  status: string;
  occurred_at: string;
};

type FinanceReport = {
  generated_at: string;
  trace: FinanceRow[];
};

const movementLabels: Record<string, string> = {
  "order.placed": "ثبت فروش",
  "order.cancelled": "لغو سفارش",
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

export function FinanceReportPage() {
  const { surface, authToken } = useWorkspace();
  const seller = surface === "seller";
  const [period, setPeriod] = useState(30);
  const [search, setSearch] = useState("");
  const endpoint = seller ? "/seller/finance/reports" : "/backoffice/finance/reports";
  const query = useQuery({
    queryKey: ["finance-report", surface, authToken, period],
    queryFn: () => {
      const from = new Date(Date.now() - period * 24 * 60 * 60 * 1000).toISOString();
      return apiRequest<FinanceReport>(endpoint + "?" + new URLSearchParams({ from }), authToken);
    },
    staleTime: 30_000,
  });
  const rows = useMemo(() => {
    const term = normalizeSearch(search);
    return (query.data?.trace ?? [])
      .filter(row => !term || [
        row.order_id, row.order_number, row.source_id, row.store_id, row.store_name,
        row.gateway_id, row.sub_gateway_id,
        movementLabel(row.kind),
      ].some(value => value && normalizeSearch(value).includes(term)))
      .sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at));
  }, [query.data, search]);
  return <>
    <PageHeader
      title={seller ? "گردش مالی فروشگاه" : "گزارش مالی"}
      description={seller ? "فروش، کمیسیون و تسویه‌های ثبت‌شدهٔ فروشگاه‌های شما" : "گردش پرداخت، وصول، کمیسیون و تسویه با مرجع هر ردیف"}
    />
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    <DataTable
      rows={rows}
      filterKey={period + ":" + search}
      searchable={false}
      showExport={false}
      loading={query.isPending}
      empty={query.isError ? "دریافت گزارش انجام نشد." : "در این بازه ردیف مالی برای نمایش نیست."}
      refresh={() => query.refetch()}
      compactToolbar
      filters={<div className="work-filter-bar">
        <TextField select label="بازهٔ گزارش" value={period} onChange={event => setPeriod(Number(event.target.value))}>
          {[30, 90, 365].map(days => <MenuItem key={days} value={days}>{number(days)} روز اخیر</MenuItem>)}
        </TextField>
        <TextField label="سفارش، نوع یا مرجع" value={search} onChange={event => setSearch(event.target.value)} />
      </div>}
      intro={query.data && <p className="muted">زمان تهیهٔ گزارش {dateTime(query.data.generated_at)}</p>}
      columns={[
        { title: "نوع", render: row => movementLabel(row.kind) },
        { title: "تاریخ", render: row => dateTime(row.occurred_at) },
        { title: "سفارش", render: row => row.order_id
          ? <Link to={"/orders/" + encodeURIComponent(row.order_id)}><bdi>{row.order_number ?? row.order_id}</bdi></Link>
          : "—" },
        { title: "فروشگاه", render: row => <bdi>{row.store_name ?? row.store_id ?? "—"}</bdi> },
        { title: "مبلغ ثبت‌شده", render: row => row.currency === "IRR" ? money(row.amount)
          : <bdi>{number(row.amount)} {row.currency}</bdi> },
        { title: "وضعیت", render: row => row.status
          ? <Status value={row.status} text={reportStatuses[row.status] ?? labels[row.status] ?? "نیازمند بررسی"} />
          : "—" },
        { title: "مرجع", render: row => <bdi>{row.source_id}</bdi> },
      ]}
    />
  </>;
}
