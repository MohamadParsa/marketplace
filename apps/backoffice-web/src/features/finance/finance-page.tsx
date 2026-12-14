import { useState } from "react";
import { Link } from "react-router-dom";
import { Alert, Button, MenuItem, Tab, Tabs, TextField } from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import {
  ActionDialog,
  DataTable,
  PageHeader,
  Status,
} from "../../shared/components";
import { labels, money, number, recordNumber } from "../../shared/format";
import type { Transfer } from "../../shared/types";
export function FinancePage() {
  const { state, can, execute } = useWorkspace();
  const [tab, setTab] = useState("all");
  const [selected, setSelected] = useState<Transfer | null>(null);
  const transfers = state.transfers ?? [];
  const [status, setStatus] = useState("");
  const [orderQuery, setOrderQuery] = useState("");
  const [store, setStore] = useState("");
  const orders = new Map((state.orders ?? []).map(order => [order.id, order]));
  const orderNumber = (id: string) => orders.get(id)?.purchase_number ?? recordNumber(state, "order", id);
  const numberQuery = orderQuery.trim().replace(/[۰-۹]/g, digit => String(digit.charCodeAt(0) - 1776)).replace(/[٠-٩]/g, digit => String(digit.charCodeAt(0) - 1632));
  function matchesContext(transfer: Transfer) {
    return (!store || transfer.store_id === store) &&
      (!numberQuery || (!!transfer.order_id && (transfer.order_id.includes(numberQuery) || String(orderNumber(transfer.order_id)).includes(numberQuery))));
  }
  return (
    <>
      <PageHeader
        title="مرکز عملیات مالی"
        description="پرداخت، بازپرداخت، برداشت و تسویه؛ قابل ردیابی تا قلم و منشأ وجه"
      />
      <Alert severity="warning" sx={{ mb: 3 }}>
        آداپتر آزمون مالی فعال است. نتیجه‌های موفق، ناموفق و نامشخص شبیه‌سازی
        می‌شوند؛ هیچ انتقال بانکی واقعی انجام نمی‌شود.
      </Alert>
      <div className="metric-grid three">
        <div className="metric">
          <span>در انتظار تعیین نتیجه</span>
          <strong>
            {number(transfers.filter((t) => t.status === "pending").length)}
          </strong>
          <small>رزرو تا نتیجه قطعی حفظ می‌شود</small>
        </div>
        <div className="metric">
          <span>نیازمند بررسی</span>
          <strong>
            {number(transfers.filter((t) => t.status === "unknown").length)}
          </strong>
          <small>وضعیت نامشخص، موفقیت محسوب نمی‌شود</small>
        </div>
        <div className="metric">
          <span>بدهی فروشگاه‌ها</span>
          <strong className="amount">
            {money(
              transfers
                .filter((t) => t.kind === "debt")
                .reduce((sum, t) => sum + t.amount, 0),
            )}
          </strong>
          <small>ناشی از بازپرداخت پس از تسویه</small>
        </div>
      </div>
      <section className="panel">
        <Tabs
          value={tab}
          onChange={(_, value) => setTab(value)}
          variant="scrollable"
          scrollButtons="auto"
        >
          <Tab value="all" label="همه تراکنش‌ها" />
          {["payment", "refund", "withdrawal", "settlement", "debt"].map(
            (value) => (
              <Tab key={value} value={value} label={labels[value]} />
            ),
          )}
        </Tabs>
        <div className="workspace-filter-fields">
          <TextField size="small" label="شماره یا شناسهٔ سفارش" value={orderQuery} onChange={event => setOrderQuery(event.target.value)} />
          <TextField select size="small" label="فروشگاه" value={store} onChange={event => setStore(event.target.value)}>
            <MenuItem value="">همهٔ فروشگاه‌ها</MenuItem>
            {(state.stores ?? []).map(row => <MenuItem key={row.id} value={row.id}>{row.name}</MenuItem>)}
          </TextField>
          <TextField select size="small" label="مرحلهٔ رسیدگی" value={status} onChange={event => setStatus(event.target.value)}>
            <MenuItem value="">همهٔ مراحل</MenuItem>
            <MenuItem value="action">نیاز به تصمیم</MenuItem>
            <MenuItem value="final">نتیجهٔ ثبت‌شده</MenuItem>
          </TextField>
        </div>
        <DataTable
          rows={transfers.filter(t => (tab === "all" || t.kind === tab) && matchesContext(t) &&
            (!status || (status === "action") === ["pending", "unknown"].includes(t.status)))}
          empty="تراکنشی با فیلترهای انتخابی پیدا نشد."
          columns={[
            {
              title: "مرجع",
              render: (t) => (
                <>
                  <b>{recordNumber(state, "transfer", t.id)}</b>
                  <small>{t.order_id ? <Link to={"/orders/" + encodeURIComponent(t.order_id)}>سفارش {orderNumber(t.order_id)}</Link> : "کیف پول"}</small>
                </>
              ),
            },
            { title: "نوع", render: (t) => labels[t.kind] },
            { title: "مبلغ", render: (t) => money(t.amount) },
            {
              title: "منشأ / قلم",
              render: (t) => (
                <>
                  <span className="code">{t.source}</span>
                  <small>{t.item_id || "—"}</small>
                </>
              ),
            },
            {
              title: "وضعیت",
              render: (t) => (
                <>
                  <Status value={t.status} />
                  <small>{t.reserved ? "وجه در رزرو" : "بدون رزرو باز"}</small>
                </>
              ),
            },
            {
              title: "عملیات",
              render: (t) => (
                <Button
                  disabled={
                    !can("transfer.resolve", "finance") ||
                    !["pending", "unknown"].includes(t.status)
                  }
                  onClick={() => setSelected(t)}
                >
                  تعیین نتیجه آزمون
                </Button>
              ),
            },
          ]}
        />
      </section>
      <section className="panel">
        <div className="section-heading">
          <div>
            <h2>دفتر ثبت نتایج قطعی</h2>
            <p>هر نتیجه موفق یک بار ثبت می‌شود؛ retry اثر مالی مضاعف ندارد.</p>
          </div>
        </div>
        <DataTable
          rows={(state.ledger ?? []).filter(entry => (!store && !numberQuery) || transfers.some(transfer => transfer.id === entry.transfer_id && matchesContext(transfer)))}
          columns={[
            { title: "شناسه انتقال", render: (e) => recordNumber(state, "transfer", e.transfer_id) },
            { title: "نوع", render: (e) => labels[e.kind] },
            { title: "مبلغ", render: (e) => money(e.amount) },
            { title: "منشأ", render: (e) => e.source },
          ]}
        />
      </section>
      {selected && (
        <ActionDialog
          open
          title="ثبت نتیجه آداپتر مالی آزمون"
          fields={[
            {
              name: "value",
              label: "نتیجه",
              options: [
                { value: "success", label: "موفق" },
                { value: "failure", label: "شکست قطعی" },
                { value: "unknown", label: "نامشخص؛ ورود به صف بررسی" },
              ],
            },
            { name: "reason", label: "دلیل / مرجع بررسی" },
          ]}
          onClose={() => setSelected(null)}
          onSubmit={(values) =>
            execute({
              action: "transfer.resolve",
              target: selected.id,
              version: selected.version,
              ...values,
            })
          }
        />
      )}
    </>
  );
}
