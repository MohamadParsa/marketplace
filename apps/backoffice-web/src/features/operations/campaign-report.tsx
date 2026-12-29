import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { apiRequest } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import { money, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";

type Summary = { id: string; day: string; source: string; medium: string; campaign: string; content?: string; visits: number; paid: number; new_customers: number; cancelled: number; revenue_rial: number; refund_rial: number };
type Item = { id: string; day: string; source: string; medium: string; campaign: string; store: string; product: string; sku: string; quantity: number; gross_rial: number };
type Report = { rows: Summary[]; lines: Item[] };
const day = new Intl.DateTimeFormat("fa-IR", { dateStyle: "short", timeZone: "Asia/Tehran" });
const displayDay = (value: string) => day.format(new Date(value + "T12:00:00+03:30"));

export function CampaignReport() {
  const preview = import.meta.env.VITE_CHERRIVA_LOCAL_PREVIEW === "true";
  const { authToken } = useWorkspace();
  const [model, setModel] = useState("last");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [content, setContent] = useState("");
  const [campaign, setCampaign] = useState("");
  const query = useQuery({
    queryKey: ["campaign-report", authToken, model, from, to],
    queryFn: () => apiRequest<Report>("/backoffice/observability/campaign/query", authToken, {
      model: preview ? model : "sms",
      from: from ? from + "T00:00:00+03:30" : undefined,
      to: to ? to + "T23:59:59.999+03:30" : undefined,
    }),
  });
  const campaigns = Array.from(new Set(query.data?.rows.map(row => row.campaign) ?? []));
  const rows = (query.data?.rows ?? []).filter(row => (!content || row.content === content) && (!campaigns.includes(campaign) || row.campaign === campaign));
  return <>
    <PageHeader title={preview ? "سنجش آزمایشی کمپین" : "ورودی کمپین پیامکی"} areaNavigation={false}
      description={preview ? "ورودها، مشاهده‌ها و پرداخت‌هایی که در محیط محلی با رضایت کاربر به کمپین نسبت داده شده‌اند." : "نشست‌های ثبت‌شده با رضایت بازدیدکننده، به تفکیک کمپین و لینک."}
      action={<Button component={Link} to="/reports" variant="outlined">مرکز گزارش‌ها</Button>}/>
    <div className="work-filter-bar">
      <PersianDateField label="از تاریخ" value={from} onChange={setFrom}/>
      <PersianDateField label="تا تاریخ" value={to} onChange={setTo}/>
      {preview ? <TextField select size="small" label="مبنای انتساب" value={model} onChange={event => setModel(event.target.value)}>
        <MenuItem value="first">اولین ورود</MenuItem><MenuItem value="last">آخرین ورود بدون جایگزینی با ورود مستقیم</MenuItem>
      </TextField> : <>
        <TextField select size="small" label="کمپین" value={campaigns.includes(campaign) ? campaign : ""}
          onChange={event => setCampaign(event.target.value)}>
          <MenuItem value="">همه کمپین‌ها</MenuItem>
          {campaigns.map(name => <MenuItem key={name} value={name}><bdi>{name}</bdi></MenuItem>)}
        </TextField>
        <TextField select size="small" label="لینک پیامک" value={content}
          onChange={event => setContent(event.target.value)}>
          <MenuItem value="">همه لینک‌ها</MenuItem>
          <MenuItem value="handsfree">هندزفری</MenuItem>
          <MenuItem value="powerbank">پاوربانک</MenuItem>
        </TextField>
      </>}
      <Button variant="outlined" disabled={query.isFetching} onClick={() => void query.refetch()}>به‌روزرسانی</Button>
    </div>
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    {!preview && query.isSuccess && <p>مجموع ورودهای ثبت‌شده در این فیلتر <strong>{number(rows.reduce((total, row) => total + row.visits, 0))}</strong></p>}
    <DataTable compactToolbar showExport={false} searchable={false} loading={query.isFetching} rows={rows}
      empty="داده‌ای برای این محدوده ثبت نشده است." columns={[
        {title:"روز",render:row=>displayDay(row.day)},
        {title:"کمپین و کانال",render:row=><bdi>{[row.campaign, row.source, row.medium].filter(Boolean).join(" / ")}</bdi>},
        ...(preview ? [] : [{title: "لینک پیامک", render: (row: Summary) => row.content === "handsfree" ? "هندزفری" : "پاوربانک"}]),
        {title:preview ? "ورود و مشاهده" : "نشست‌ها",render:row=>number(row.visits)},
        ...(preview ? [
        {title:"پرداخت قطعی",render:(row: Summary)=>number(row.paid)},
        {title:"خریدار جدید",render:(row: Summary)=>number(row.new_customers)},
        {title:"سفارش لغوشده",render:(row: Summary)=>number(row.cancelled)},
        {title:"مبلغ سفارش‌های پرداخت‌شده",render:(row: Summary)=>money(row.revenue_rial)},
        {title:"استرداد ثبت‌شده",render:(row: Summary)=>money(row.refund_rial)},
        ] : []),
      ]}/>
    {preview && <details className="work-queue dashboard-secondary">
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
    </details>}
  </>;
}
