import { useCallback, useEffect, useState } from "react";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { Link } from "react-router-dom";
import { DataTable, Status } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { dateTime, number } from "../../shared/format";
import { baleEventName } from "../commerce/bale-events";

type Item = {
  sms_template_key?: string;
  id: string;
  event: string;
  channel: string;
  fallback_from_bale?: boolean;
  purchase_number: number;
  status: string;
  attempts: number;
  due_at: string;
  history: { at: string; outcome: string; provider_id?: string }[];
};

const states: Record<string, string> = {
  accepted: "پذیرش سرویس", temporary: "خطای موقت", permanent: "خطای دائمی",
  cancelled: "لغو ارسال", pending: "در صف",
  "awaiting-sms-template": "در انتظار تنظیم الگوی پیامک",
  "legacy-sms-format": "پیام ثبت‌شده با روش قبلی ارسال پیامک",
  retry: "در انتظار تلاش بعد", sending: "در حال ارسال",
  sent: "پذیرفته‌شده توسط سرویس", delivered: "تحویل‌شده", failed: "شکست نهایی",
  unknown: "نتیجه نامشخص؛ نیازمند پیگیری", blocked: "پیکربندی ناقص",
};
const statusOptions = ["pending", "awaiting-sms-template", "retry", "sending", "sent", "delivered", "failed", "unknown", "blocked", "cancelled"];

export function MessageDeliveryPanel({ search = "" }: { search?: string }) {
  const { authToken } = useWorkspace();
  const [items, setItems] = useState<Item[]>([]);
  const [status, setStatus] = useState("");
  const [query, setQuery] = useState(search);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(true);
  const load = useCallback(async (signal?: AbortSignal) => {
    setBusy(true);
    setError("");
    try {
      const response = await fetch((import.meta.env.VITE_API_BASE_URL ?? "") + "/backoffice/messages", {
        headers: { Authorization: "Bearer " + authToken }, cache: "no-store", signal,
      });
      if (!response.ok) throw new Error(response.status === 403
        ? "مجوز مشاهدهٔ صف پیام‌ها را ندارید." : "دریافت صف پیام‌ها انجام نشد.");
      const data = await response.json() as Item[];
      if (!signal?.aborted) setItems(data);
    } catch (problem) {
      if (!signal?.aborted) setError((problem as Error).message);
    } finally {
      if (!signal?.aborted) setBusy(false);
    }
  }, [authToken]);
  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [load]);
  const rows = items.filter(item => (!status || item.status === status) &&
    JSON.stringify(item).toLowerCase().includes(query.trim().toLowerCase()));

  return <section className="work-queue" aria-label="صف و سابقهٔ پیام‌ها">

    {error ? <Alert severity="error" action={<Button onClick={() => void load()}>تلاش مجدد</Button>}>{error}</Alert> :
      <DataTable compactToolbar searchable={false} rows={rows} loading={busy} refresh={() => load()} countLabel="پیام"
        filters={<div className="work-filter-bar">
          <TextField size="small" placeholder="شماره سفارش یا رویداد" inputProps={{"aria-label":"جست‌وجوی پیام"}} value={query} onChange={event => setQuery(event.target.value)}/>
          <TextField select size="small" label="وضعیت ارسال" value={status} onChange={event => setStatus(event.target.value)}>
            <MenuItem value="">همهٔ وضعیت‌ها</MenuItem>
            {statusOptions.map(value => <MenuItem key={value} value={value}>{states[value]}</MenuItem>)}
          </TextField>
        </div>}
        empty={status || query ? "پیامی با این فیلتر پیدا نشد." : "هنوز پیامی در صف ثبت نشده است."}
        columns={[
          { title: "سفارش", render: row => row.purchase_number
            ? <Link to={"/orders?q=" + encodeURIComponent(row.purchase_number)}>{number(row.purchase_number)}</Link> : "—" },
          { title: "رویداد", render: row => row.sms_template_key === "seller.order.accepted" ? "ثبت سفارش برای فروشنده"
            : row.sms_template_key === "staff.supply.exception" ? "مشکل تأمین برای تیم پشتیبانی"
            : row.event === "product.alert" ? "اعلان کالا"
            : row.event === "product.email-verification" ? "تأیید ایمیل اعلان" : baleEventName(row.event) },
          { title: "کانال", render: row => row.channel === "email" ? "ایمیل" :
            row.fallback_from_bale ? "پیامک جایگزین بله" : row.channel === "sms" ? "پیامک" :
              row.channel === "bale-safir" ? "بله از طریق سفیر" : "گروه بله" },
          { title: "وضعیت", render: row => <Status value={row.status} text={states[row.status] ?? row.status}/> },
          { title: "تعداد تلاش", render: row => number(row.attempts) + " / ۴" },
          { title: "زمان تلاش بعد", render: row => ["retry", "pending"].includes(row.status) ? dateTime(row.due_at) : "—" },
          { title: "سابقه", render: row => <details><summary>مشاهدهٔ تلاش‌ها</summary>
            {row.history?.map((entry, index) => <p key={index}>{dateTime(entry.at)} · {states[entry.outcome] ?? entry.outcome}
              {entry.provider_id ? " · مرجع سرویس: " + entry.provider_id : ""}</p>)}
          </details> },
        ]} />}
  </section>;
}
