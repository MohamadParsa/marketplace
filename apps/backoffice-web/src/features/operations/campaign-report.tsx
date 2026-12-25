import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { apiRequest } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import { money, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";

type Summary = { id: string; day: string; source: string; medium: string; campaign: string; visits: number; paid: number; new_customers: number; cancelled: number; revenue_rial: number; refund_rial: number };
type Item = { id: string; day: string; source: string; medium: string; campaign: string; store: string; product: string; sku: string; quantity: number; gross_rial: number };
type Report = { rows: Summary[]; lines: Item[] };
const day = new Intl.DateTimeFormat("fa-IR", { dateStyle: "short", timeZone: "Asia/Tehran" });
const displayDay = (value: string) => day.format(new Date(value + "T12:00:00+03:30"));

export function CampaignReport() {
  const { authToken } = useWorkspace();
  const [model, setModel] = useState("last");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const query = useQuery({
    queryKey: ["campaign-report", authToken, model, from, to],
    queryFn: () => apiRequest<Report>("/backoffice/observability/campaign/query", authToken, {
      model,
      from: from ? from + "T00:00:00+03:30" : undefined,
      to: to ? to + "T23:59:59+03:30" : undefined,
    }),
  });
  return <>
    <PageHeader title="سنجش آزمایشی کمپین" areaNavigation={false}
      description="ورودها، مشاهده‌ها و پرداخت‌هایی که در محیط محلی با رضایت کاربر به کمپین نسبت داده شده‌اند."
      action={<Button component={Link} to="/reports" variant="outlined">مرکز گزارش‌ها</Button>}/>
    <div className="work-filter-bar">
      <PersianDateField label="از تاریخ" value={from} onChange={setFrom}/>
      <PersianDateField label="تا تاریخ" value={to} onChange={setTo}/>
      <TextField select size="small" label="مبنای انتساب" value={model} onChange={event => setModel(event.target.value)}>
        <MenuItem value="first">اولین ورود</MenuItem><MenuItem value="last">آخرین ورود بدون جایگزینی با ورود مستقیم</MenuItem>
      </TextField>
      <Button variant="outlined" disabled={query.isFetching} onClick={() => void query.refetch()}>به‌روزرسانی</Button>
    </div>
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    <DataTable compactToolbar showExport={false} searchable={false} loading={query.isFetching} rows={query.data?.rows ?? []}
      empty="داده‌ای برای این محدوده ثبت نشده است." columns={[
        {title:"روز",render:row=>displayDay(row.day)},
        {title:"کمپین و کانال",render:row=><bdi>{[row.campaign, row.source, row.medium].filter(Boolean).join(" / ")}</bdi>},
        {title:"ورود و مشاهده",render:row=>number(row.visits)},
        {title:"پرداخت قطعی",render:row=>number(row.paid)},
        {title:"خریدار جدید",render:row=>number(row.new_customers)},
        {title:"سفارش لغوشده",render:row=>number(row.cancelled)},
        {title:"مبلغ سفارش‌های پرداخت‌شده",render:row=>money(row.revenue_rial)},
        {title:"استرداد ثبت‌شده",render:row=>money(row.refund_rial)},
      ]}/>
    <details className="work-queue dashboard-secondary">
      <summary>ریز کالا و فروشگاه</summary>
      <p>مبلغ اقلام از قیمت ثبت‌شدهٔ همان سفارش محاسبه می‌شود.</p>
      <DataTable compactToolbar showExport={false} searchable={false} rows={query.data?.lines ?? []} columns={[
        {title:"روز",render:row=>displayDay(row.day)},
        {title:"کانال و کمپین",render:row=><bdi>{[row.source,row.medium,row.campaign].filter(Boolean).join(" / ")}</bdi>},
        {title:"فروشگاه",render:row=>row.store || "—"},
        {title:"کالا",render:row=>row.product},
        {title:"کد تنوع",render:row=><bdi>{row.sku || "—"}</bdi>},
        {title:"تعداد",render:row=>number(row.quantity)},
        {title:"مبلغ اقلام",render:row=>money(row.gross_rial)},
      ]}/>
    </details>
  </>;
}
