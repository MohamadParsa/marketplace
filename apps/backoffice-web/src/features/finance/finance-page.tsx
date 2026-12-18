import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { WorkTopics } from "../../shared/workspace-layout";
import { Button, MenuItem, TextField } from "@mui/material";
import { AccountBalanceWalletOutlined, ErrorOutline, ScheduleOutlined } from "@mui/icons-material";
import { EditorTabs } from "../../shared/editor-tabs";
import { useWorkspace } from "../../shared/workspace";
import {
  ActionDialog,
  DataTable,
  PageHeader,
  Status,
  WorkMetrics,
} from "../../shared/components";
import { labels, money, number, recordNumber } from "../../shared/format";
import type { Transfer } from "../../shared/types";
export function FinancePage() {
  const { state, can, execute } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const requested = params.get("tab");
  const view = requested === "ledger" || requested === "wallet" ? requested : "queue";
  const setView = (value: string) => {
    const next = new URLSearchParams(params);
    if (value === "queue") next.delete("tab");
    else next.set("tab", value);
    setParams(next);
  };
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
        description="پرداخت، بازپرداخت، برداشت و تسویه تا قلم و منشأ وجه"
        areaNavigation={false}
        action={<Button component={Link} to="/wallet-operations" variant="outlined">صف کیف پول</Button>}
      />
      <details className="compact-editor-box finance-environment-note">
        <summary>عملیات این صفحه آزمایشی است</summary>
        <p>آداپتر این صفحه نتیجهٔ انتقال بانکی را شبیه‌سازی می‌کند.</p>
      </details>
      <WorkMetrics label="وضعیت عملیات مالی" items={[
        {title:"در انتظار تعیین نتیجه", value:number(transfers.filter(t => t.status === "pending").length), icon:<ScheduleOutlined/>, onClick:() => {setView("queue");setTab("all");setStatus("pending");}},
        {title:"نیازمند بررسی", value:number(transfers.filter(t => t.status === "unknown").length), icon:<ErrorOutline/>, onClick:() => {setView("queue");setTab("all");setStatus("unknown");}},
        {title:"بدهی فروشگاه‌ها", value:money(transfers.filter(t => t.kind === "debt").reduce((sum,t) => sum+t.amount,0)), icon:<AccountBalanceWalletOutlined/>, onClick:() => {setView("queue");setTab("debt");setStatus("");}},
      ]}/>
      <EditorTabs contained label="نماهای عملیات مالی" value={view} onChange={setView} panels={[
        {id:"queue",label:"صف عملیات",content:view === "queue" && <DataTable searchable={false} compactToolbar refresh={true} filters={<div className="work-filter-bar">
          <TextField label="شماره یا شناسهٔ سفارش" value={orderQuery} onChange={event => setOrderQuery(event.target.value)} />
          <TextField select label="فروشگاه" value={store} onChange={event => setStore(event.target.value)}>
            <MenuItem value="">همهٔ فروشگاه‌ها</MenuItem>
            {(state.stores ?? []).map(row => <MenuItem key={row.id} value={row.id}>{row.name}</MenuItem>)}
          </TextField>
          {view === "queue" && <>
            <TextField select label="نوع تراکنش" value={tab} onChange={event => setTab(event.target.value)}>
              <MenuItem value="all">همهٔ تراکنش‌ها</MenuItem>
              {["payment", "refund", "withdrawal", "settlement", "debt"].map(value => <MenuItem key={value} value={value}>{labels[value]}</MenuItem>)}
            </TextField>
            <TextField select label="مرحلهٔ رسیدگی" value={status} onChange={event => setStatus(event.target.value)}>
              <MenuItem value="">همهٔ مراحل</MenuItem>
              <MenuItem value="action">نیاز به تصمیم</MenuItem>
              <MenuItem value="pending">در انتظار تعیین نتیجه</MenuItem>
              <MenuItem value="unknown">نیازمند بررسی</MenuItem>
              <MenuItem value="final">نتیجهٔ ثبت‌شده</MenuItem>
            </TextField>
          </>}
        </div>}
          rows={transfers.filter(t => (tab === "all" || t.kind === tab) && matchesContext(t) &&
            (!status || (status === "action" ? ["pending","unknown"].includes(t.status) : status === "final" ? !["pending","unknown"].includes(t.status) : t.status === status)))}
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
} ,
        {id:"ledger",label:"دفتر نتایج قطعی",content:view === "ledger" && <DataTable searchable={false} compactToolbar refresh={true} filters={<div className="work-filter-bar">
          <TextField label="شماره یا شناسهٔ سفارش" value={orderQuery} onChange={event => setOrderQuery(event.target.value)} />
          <TextField select label="فروشگاه" value={store} onChange={event => setStore(event.target.value)}>
            <MenuItem value="">همهٔ فروشگاه‌ها</MenuItem>
            {(state.stores ?? []).map(row => <MenuItem key={row.id} value={row.id}>{row.name}</MenuItem>)}
          </TextField>

        </div>}
          rows={(state.ledger ?? []).filter(entry => (!store && !numberQuery) || transfers.some(transfer => transfer.id === entry.transfer_id && matchesContext(transfer)))}
          columns={[
            { title: "شناسه انتقال", render: (e) => recordNumber(state, "transfer", e.transfer_id) },
            { title: "نوع", render: (e) => labels[e.kind] },
            { title: "مبلغ", render: (e) => money(e.amount) },
            { title: "منشأ", render: (e) => e.source },
          ]}
        />
},
        {id:"wallet",label:"کیف پول و بازپرداخت",content:view === "wallet" && <div className="work-content-body">
          <WorkTopics label="مسیرهای مالی" items={[
            { to: "/wallet-operations", label: "واریز، برداشت و بازپرداخت", description: "رسیدها و درخواست‌های در انتظار بررسی", icon: <AccountBalanceWalletOutlined/> },
            { to: "/pricing", label: "قیمت و کمیسیون", description: "قوانین و زمان اثر کمیسیون", icon: <ScheduleOutlined/> },
          ]}/>
        </div>},
      ]}/>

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
