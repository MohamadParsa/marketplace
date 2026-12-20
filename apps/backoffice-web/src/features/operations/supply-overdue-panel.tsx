import { useState } from "react";
import { Alert, Button, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { useWorkspace } from "../../shared/workspace";
import { apiRequest } from "../../shared/api";
import { DataTable, Status } from "../../shared/components";

type Row = {
  order_id: string;
  purchase_number: string;
  store_id: string;
  store_name: string;
  paid_at: string;
  deadline: string;
  overdue_minutes: number;
  lead_days: number;
  day_basis: string;
  calendar_version: number;
};
type View = { rows: Row[]; checked_at: string; missing_deadline_count: number };
const instant = (value: string) =>
  new Date(value).toLocaleString("fa-IR", {
    timeZone: "Asia/Tehran",
    dateStyle: "medium",
    timeStyle: "short",
  });
const searchNumber = (value: string) => value
  .replace(/[۰-۹]/g, digit => String(digit.charCodeAt(0) - 1776))
  .replace(/[٠-٩]/g, digit => String(digit.charCodeAt(0) - 1632))
  .trim();

export function SupplyOverduePanel() {
  const { authToken, surface, can, role } = useWorkspace();
  const [search, setSearch] = useState("");
  const [draft, setDraft] = useState("");
  const enabled =
    surface === "seller" ||
    can("commerce.orders.read") ||
    ["operations", "support", "finance"].includes(role);
  const query = useQuery({
    queryKey: ["supply-overdue", surface, authToken],
    enabled,
    refetchInterval: 60_000,
    refetchOnWindowFocus: false,
    queryFn: () => apiRequest<View>(`/${surface}/orders/supply-overdue`, authToken),
  });
  if (!enabled) return null;
  const rows = (query.error ? [] : query.data?.rows ?? [])
    .filter(row => searchNumber([row.order_id, row.purchase_number, row.store_name].join(" ")).includes(search))
    .map(row => ({ ...row, id: row.order_id }));
  return (
    <section aria-label="صف تأخیر تأمین">
      {query.error && <Alert severity="error">دریافت صف انجام نشد. دوباره تلاش کنید.</Alert>}
      <DataTable
        searchable={false}
        compactToolbar
        loading={query.isFetching}
        refresh={() => query.refetch({ throwOnError: true })}
        intro={
          <div className="work-content-body">
            <h2>صف تأخیر تأمین</h2>
            <p>مرسوله‌های پرداخت‌شده‌ای که هنوز تأمین نشده‌اند و مهلت ثبت‌شدهٔ آن‌ها گذشته است.</p>
            {query.data && <small>آخرین بررسی به وقت تهران · {instant(query.data.checked_at)}</small>}
            {!!query.data?.missing_deadline_count && !query.error && (
              <Alert severity="warning">
                {query.data.missing_deadline_count.toLocaleString("fa-IR")} سفارش منتظر تأمین مهلت ثبت‌شده ندارد. پروندهٔ سفارش را بررسی کنید.
              </Alert>
            )}
          </div>
        }
        filters={
          <form className="work-filter-bar" onSubmit={event => {
            event.preventDefault();
            setSearch(searchNumber(draft));
          }}>
            <TextField size="small" label="شماره سفارش یا نام فروشگاه"
              value={draft} onChange={event => setDraft(event.target.value)} />
            <Button type="submit" variant="outlined" size="small">جست‌وجو</Button>
          </form>
        }
        rows={rows}
        empty={search ? "مرسوله‌ای با این جست‌وجو پیدا نشد." : "مرسوله‌ای خارج از مهلت تأمین در صف نیست."}
        columns={[
          { title: "سفارش / فروشگاه", render: row => <><b>{row.purchase_number ? "#" + row.purchase_number : "شمارهٔ سفارش ثبت نشده"}</b><small>{row.store_name}</small></> },
          { title: "مهلت تأمین", render: row => <><b>{instant(row.deadline)}</b><small>
            {row.lead_days.toLocaleString("fa-IR")} روز {row.day_basis === "calendar" ? "تقویمی" : "کاری"} · تقویم نسخهٔ {row.calendar_version.toLocaleString("fa-IR")}
          </small></> },
          { title: "تأخیر", render: row => <Status value="pending" text={row.overdue_minutes.toLocaleString("fa-IR") + " دقیقه"}/> },
          { title: "پرداخت قطعی", render: row => instant(row.paid_at) },
          { title: "پیگیری", render: row => <div className="work-row-actions">
            <Button component={Link} to={"/orders/" + encodeURIComponent(row.order_id)} size="small" variant="outlined">جزئیات سفارش</Button>
            {surface === "backoffice" && <Button component={Link}
              to={"/support?order=" + encodeURIComponent(row.order_id)} size="small">پرونده‌های مرتبط</Button>}
          </div> },
        ]}
      />
    </section>
  );
}
