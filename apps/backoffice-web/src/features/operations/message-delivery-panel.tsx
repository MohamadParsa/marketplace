import { useCallback, useEffect, useState } from "react";
import { Alert, Button, Chip, MenuItem, TextField } from "@mui/material";
import { Link } from "react-router-dom";
import { DataTable } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { date, number } from "../../shared/format";
import { baleEventName } from "../commerce/bale-events";

type Item = {
  id: string;
  event: string;
  channel: string;
  purchase_number: number;
  status: string;
  attempts: number;
  due_at: string;
  history: { at: string; outcome: string; provider_id?: string }[];
};

const states: Record<string, string> = {
  accepted: "پذیرش سرویس", temporary: "خطای موقت", permanent: "خطای دائمی",
  cancelled: "لغو ارسال؛ مقصد غیرفعال یا تغییرکرده", pending: "در صف",
  retry: "در انتظار تلاش بعد", sending: "در حال ارسال",
  sent: "پذیرفته‌شده توسط سرویس", delivered: "تحویل‌شده", failed: "شکست نهایی",
  unknown: "نتیجه نامشخص؛ نیازمند پیگیری", blocked: "پیکربندی ناقص",
};
const statusOptions = ["pending", "retry", "sending", "sent", "delivered", "failed", "unknown", "blocked", "cancelled"];

export function MessageDeliveryPanel({ search = "" }: { search?: string }) {
  const { authToken } = useWorkspace();
  const [items, setItems] = useState<Item[]>([]);
  const [status, setStatus] = useState("");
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
    JSON.stringify(item).toLowerCase().includes(search.toLowerCase()));

  return <section className="panel">
    <h2>صف و سابقه پیام‌ها</h2>
    <Alert severity="info">نتیجهٔ «پذیرفته‌شده توسط سرویس» به معنی تحویل به گیرنده نیست. برای خطای موقت تا سه تلاش مجدد انجام می‌شود.</Alert>
    <div className="workspace-filter-fields">
      <TextField select size="small" label="وضعیت ارسال" value={status} onChange={event => setStatus(event.target.value)}>
        <MenuItem value="">همهٔ وضعیت‌ها</MenuItem>
        {statusOptions.map(value => <MenuItem key={value} value={value}>{states[value]}</MenuItem>)}
      </TextField>
      <Button variant="outlined" disabled={busy} onClick={() => void load()}>به‌روزرسانی صف پیام‌ها</Button>
    </div>
    {error ? <Alert severity="error">{error}</Alert> : busy ? <p role="status">در حال دریافت صف پیام‌ها…</p> :
      <DataTable searchable={false} rows={rows}
        empty={status || search ? "پیامی با این فیلتر پیدا نشد." : "هنوز پیامی در صف ثبت نشده است."}
        columns={[
          { title: "سفارش", render: row => row.purchase_number
            ? <Link to={"/orders?q=" + encodeURIComponent(row.purchase_number)}>{number(row.purchase_number)}</Link> : "—" },
          { title: "رویداد", render: row => row.event === "product.alert" ? "اعلان کالا"
            : row.event === "product.email-verification" ? "تأیید ایمیل اعلان" : baleEventName(row.event) },
          { title: "کانال", render: row => row.channel === "email" ? "ایمیل" : row.channel === "sms" ? "پیامک" : "بله" },
          { title: "وضعیت", render: row => <Chip className="message-queue-status" size="small"
            color={row.status === "delivered" ? "success" : row.status === "failed" ? "error" : row.status === "blocked" ? "warning" : "default"}
            label={states[row.status] ?? row.status} /> },
          { title: "تعداد تلاش", render: row => number(row.attempts) + " / ۴" },
          { title: "زمان تلاش بعد", render: row => ["retry", "pending"].includes(row.status) ? date(row.due_at) : "—" },
          { title: "سابقه", render: row => <details><summary>مشاهدهٔ تلاش‌ها</summary>
            {row.history?.map((entry, index) => <p key={index}>{date(entry.at)} · {states[entry.outcome] ?? entry.outcome}
              {entry.provider_id ? " · مرجع سرویس: " + entry.provider_id : ""}</p>)}
          </details> },
        ]} />}
  </section>;
}
