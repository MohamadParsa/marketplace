import { AssignmentOutlined, MoveToInboxOutlined } from "@mui/icons-material";
import { WorkMenu, WorkNavigation, WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import {MessageDeliveryPanel} from "./message-delivery-panel";
import { FinanceDueNotifications } from "../finance/finance-due-notifications";
import { TextField } from "@mui/material";
import { FilterPanel } from "../../shared/filter-panel";
import { useState } from "react";
import { SupplyOverduePanel } from "./supply-overdue-panel";
import { OrderOperationsPanel } from "./order-operations-panel";
import {
  deliveryPromise,
  shippingCharge,
} from "../../../../../packages/commerce-client/shipping-presentation";
import { Link, useParams } from "react-router-dom";
import { Alert, Button } from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import {
  ActionDialog,
  DataTable,
  PageHeader,
  Status,
  type Field,
} from "../../shared/components";
import { date, money, number, labels, recordNumber, displayRecord } from "../../shared/format";
import type { Command } from "../../shared/types";
export function OperationsPage({
  section,
}: {
  section: "orders" | "support" | "assignments" | "notifications" | "reports";
}) {
  const { state, can, execute } = useWorkspace();
  const { id } = useParams();
  const [dialog, setDialog] = useState<{
    title: string;
    fields: Field[];
    command: Command;
  } | null>(null);
  const [search, setSearch] = useState(() =>
    section === "support"
      ? (new URLSearchParams(location.search).get("order") ?? "")
      : "",
  );
  const open = (
    title: string,
    command: Command,
    fields: Field[] = [{ name: "reason", label: "دلیل / یادداشت عملیات" }],
  ) => setDialog({ title, command, fields });
  const titles = {
    orders: "سفارش‌ها",
    support: "پشتیبانی و پرونده‌ها",
    assignments: "تأمین جایگزین",
    notifications: "اعلان‌ها",
    reports: "گزارش‌ها و تاریخچه",
  };
  const filter = <T,>(rows: T[]) =>
    rows.filter((row) =>
      JSON.stringify(row).toLowerCase().includes(search.toLowerCase()),
    );
  const seller = (storeId: string) =>
    state.stores?.find((s) => s.id === storeId)?.name ?? storeId;
  const product = (productId: string) =>
    state.products?.find((p) => p.id === productId)?.name ?? productId;
  const selected = state.orders?.find((o) => o.id === id);
  const [searchDraft, setSearchDraft] = useState(search);
  const params = new URLSearchParams(location.search);
  const targetCase = params.get("case");
  const caseRows = filter((state.cases ?? []).filter(c => !targetCase || c.id === targetCase));
  const assignments = filter(state.assignments ?? []);
  const supportNav = <WorkNavigation label="پشتیبانی و مرجوعی" items={[
    { to: "/support-tickets", label: "تیکت‌های مشتری" },
    { to: "/support", label: "پرونده‌های مرجوعی", current: section === "support" },
    ...(can("assignments.read", "support") ? [{ to: "/assignments", label: "تأمین جایگزین", current: section === "assignments" }] : []),
  ]}/>;
  const queueFilter = <form className="work-filter-bar" onSubmit={event => {
    event.preventDefault();
    setSearch(searchDraft.trim());
  }}>
    <TextField size="small" placeholder={section === "support" ? "دلیل یا شناسهٔ پرونده" : "شناسهٔ واگذاری یا فروشگاه"}
      inputProps={{"aria-label": "جست‌وجو در صف"}} value={searchDraft} onChange={event => {
        setSearchDraft(event.target.value);
        if (!event.target.value) setSearch("");
      }}/>
    <Button size="small" type="submit" variant="outlined">جست‌وجو</Button>
    {targetCase && <Button component={Link} to="/support" size="small" onClick={() => {setSearch("");setSearchDraft("");}}>نمایش همهٔ پرونده‌ها</Button>}
  </form>;

  return (
    <>
      <PageHeader
        title={
          selected
            ? `جزئیات سفارش ${selected.purchase_number ?? recordNumber(state, "order", selected.id)}`
            : titles[section]
        }
        description={section === "support" ? "پروندهٔ مشتری را از دریافت درخواست تا نتیجهٔ بررسی پیگیری کنید." : section === "assignments" ? "فروشگاه تأمین‌کننده و وضعیت واگذاری هر قلم را ببینید." : "پیگیری مرحله‌های عملیات و بررسی تاریخچه؛ هر تصمیم با عامل و دلیل ثبت می‌شود."}
        areaNavigation={section !== "assignments" && section !== "support"}
      />
      {section === "orders" && !selected && <SupplyOverduePanel />}
      {selected ? (
        <>
          <Link to="/orders">← بازگشت به سفارش‌ها</Link>
          <div className="detail-grid">
            <section className="panel detail">
              <h2>اطلاعات سفارش</h2>
              <dl>
                <dt>خرید چندفروشگاهی</dt>
                <dd>{selected.purchase_number ?? recordNumber(state, "order", selected.id)}</dd>
                <dt>فروشگاه</dt>
                <dd>
                  {selected.store_display_name || seller(selected.store_id)}
                </dd>
                <dt>شهر مقصد</dt>
                <dd>{selected.city}</dd>
                <dt>زمان ثبت</dt>
                <dd>{date(selected.created_at)}</dd>
                <dt>پرداخت</dt>
                <dd>
                  <Status value={selected.payment} />
                </dd>
                <dt>عملیات</dt>
                <dd>
                  <Status value={selected.status} />
                </dd>
                <dt>بسته‌ها</dt>
                <dd>
                  {selected.packages.join("، ") || "هنوز بسته‌ای ثبت نشده"}
                </dd>
              </dl>
              {selected.delivery_from && (
                <section aria-label="وعده ثبت‌شدهٔ حمل">
                  <h3>
                    {selected.shipping_terms?.name ?? selected.shipping_method}
                  </h3>
                  <p>
                    {shippingCharge(
                      selected.shipping_terms?.collection_mode,
                      String((selected.shipping_terms?.fee ?? 0) / 10),
                    )}
                  </p>
                  <p>
                    {deliveryPromise(
                      selected.delivery,
                      selected.delivery_from,
                      selected.delivery_to ?? selected.delivery_from,
                    )}
                  </p>
                </section>
              )}
              {selected.status === "shipped" && !selected.checkout_id && (
                <Button
                  disabled={!can("order.deliver", "support")}
                  variant="contained"
                  onClick={() =>
                    open("تأیید دریافت توسط پشتیبانی", {
                      action: "order.deliver",
                      target: selected.id,
                      version: selected.version,
                    })
                  }
                >
                  ثبت دریافت با دلیل
                </Button>
              )}
            </section>
            <section className="panel detail">
              <h2>اقلام ثبت‌شدهٔ خرید</h2>
              <DataTable
                searchable={false}
                rows={selected.items}
                columns={[
                  { title: "محصول", render: (i) => product(i.product_id) },
                  { title: "تعداد", render: (i) => number(i.quantity) },
                  { title: "قیمت ثبت‌شده", render: (i) => money(i.unit_price) },
                  {
                    title: "وضعیت",
                    render: (i) => <Status value={i.status} />,
                  },
                ]}
              />
              <Alert severity="info" sx={{ mt: 3 }}>
                ویرایش محصول یا تعرفه جاری، داده تاریخی این خرید را تغییر
                نمی‌دهد.
              </Alert>
            </section>
          </div>
          {selected.checkout_id && <OrderOperationsPanel id={selected.id} />}
        </>
      ) : (
        <section className={section === "support" || section === "assignments" || section === "notifications" ? "work-stack" : "panel"}>
          {section !== "support" && section !== "assignments" && section !== "notifications" && <FilterPanel onSearch={() => setSearch(searchDraft)}>
            <TextField
              label="جست‌وجو"

              placeholder="جست‌وجو با شناسه، فروشگاه یا وضعیت…"
              value={searchDraft}
              onChange={(e) => setSearchDraft(e.target.value)}
            />
          </FilterPanel>}
          {section === "orders" && (
            <DataTable
              searchable={false}
              rows={filter(state.orders ?? [])}
              columns={[
                {
                  title: "سفارش / خرید",
                  render: (o) => (
                    <>
                      <Link to={"/orders/" + o.id}>
                        <b>سفارش {o.purchase_number ?? recordNumber(state, "order", o.id)}</b>
                      </Link>
                      <small>
                        {o.purchase_number
                          ? "گروه ارسال فروشگاه"
                          : o.purchase_id}
                      </small>
                    </>
                  ),
                },
                {
                  title: "فروشگاه",
                  render: (o) => o.store_display_name || seller(o.store_id),
                },
                { title: "مقصد", render: (o) => o.city },
                {
                  title: "مبلغ کالا",
                  render: (o) =>
                    money(
                      o.items.reduce(
                        (s, i) => s + i.unit_price * i.quantity,
                        0,
                      ),
                    ),
                },
                {
                  title: "پرداخت",
                  render: (o) => <Status value={o.payment} />,
                },
                { title: "وضعیت", render: (o) => <Status value={o.status} /> },
                {
                  title: "جزئیات",
                  render: (o) => (
                    <Button component={Link} to={"/orders/" + o.id}>
                      مشاهده
                    </Button>
                  ),
                },
              ]}
            />
          )}

          {section === "support" && <WorkQueue title="صف رسیدگی" navigation={supportNav} filters={queueFilter}
            empty={!caseRows.length ? "پرونده‌ای در صف رسیدگی پیدا نشد." : undefined}>
            {caseRows.map(c => {
              const order = state.orders?.find(o => o.id === c.order_id);
              const orderLabel = order?.purchase_number ?? recordNumber(state, "order", c.order_id);
              return <WorkQueueRow key={c.id} icon={<AssignmentOutlined/>}
                title={<>پروندهٔ {recordNumber(state, "case", c.id)} · سفارش {orderLabel}</>}
                description={<>{labels[c.kind] ?? c.kind}{c.reason && " · " + c.reason}{c.deadline && <small>مهلت رسیدگی {date(c.deadline)}</small>}</>}
                status={<Status value={c.status}/>}
                action={<div className="work-row-actions">
                  <Button component={Link} size="small" variant="outlined" to={"/orders/" + encodeURIComponent(order?.purchase_id || c.order_id)}>پروندهٔ سفارش</Button>
                  <WorkMenu label="اقدام برای پرونده" items={[
                    {label:"شروع رسیدگی",disabled:!can("case.start","support")||c.status!=="open",run:()=>open("شروع رسیدگی",{action:"case.start",target:c.id,version:c.version})},
                    {label:"درخواست بازپرداخت قلم",disabled:!can("case.refund","support")||c.status==="closed"||c.status==="refund-pending",run:()=>open("درخواست بازپرداخت قلم",{action:"case.refund",target:c.id,version:c.version})},
                    {label:"تأمین جایگزین",disabled:!can("case.assign","support")||c.status==="closed"||c.status==="assigned",run:()=>open(
                      "واگذاری تأمین جایگزین",{action:"case.assign",target:c.id,version:c.version},
                      [{name:"value",label:"فروشگاه جایگزین",options:(state.stores??[]).filter(store=>store.active&&store.id!==order?.store_id).map(store=>({value:store.id,label:store.name}))},
                      {name:"reason",label:"دلیل واگذاری"}],
                    )},
                    {label:"بستن پرونده",disabled:!can("case.close","support")||c.status==="closed",run:()=>open("بستن پرونده",{action:"case.close",target:c.id,version:c.version})},
                  ]}/>
                </div>}/>;
            })}
          </WorkQueue>}
          {section === "assignments" && <WorkQueue title="تأمین جایگزین اقلام" navigation={supportNav} filters={queueFilter}
            empty={!assignments.length ? <>واگذاری‌ای پیدا نشد. برای ثبت واگذاری، <Link to="/support">پروندهٔ مربوط به سفارش</Link> را باز کنید.</> : undefined}>
            {assignments.map(a => {
              const source = state.cases?.find(c => c.id === a.case_id);
              const item = state.orders?.find(order => order.id === source?.order_id)?.items.find(item => item.id === a.item_id);
              return <WorkQueueRow key={a.id} icon={<MoveToInboxOutlined/>}
                title={<>واگذاری {recordNumber(state, "assignment", a.id)} · {seller(a.store_id)}</>}
                description={<>{item ? product(item.product_id) : a.item_id}<small>{a.contract_version || "نسخهٔ قرارداد پس از تأیید فروشنده ثبت می‌شود"}</small></>}
                status={<Status value={a.status}/>}
                action={<Button component={Link} size="small" variant="outlined" to={"/support?case=" + encodeURIComponent(a.case_id)}>مشاهدهٔ پرونده</Button>}/>;
            })}
          </WorkQueue>}
          {section === "notifications" && <>
            {can("finance.read", "finance") && <FinanceDueNotifications />}
            <MessageDeliveryPanel search={search} />
          </>}
          {section === "reports" && (
            <DataTable
              searchable={false}
              rows={filter([...(state.audit ?? [])].reverse())}
              empty="هنوز عملیاتی ثبت نشده است."
              columns={[
                {
                  title: "نوع عملیات",
                  render: (a) => <span className="code">{a.action}</span>,
                },
                { title: "عامل", render: (a) => state.users?.find(u => u.id === a.actor)?.name ?? recordNumber(state, "user", a.actor) },
                { title: "هدف", render: (a) => a.target ? displayRecord(state, a.target) : "رکورد جدید" },
                { title: "دلیل", render: (a) => a.reason || "—" },
                { title: "زمان", render: (a) => date(a.at) },
              ]}
            />
          )}
        </section>
      )}
      {dialog && (
        <ActionDialog
          open
          title={dialog.title}
          guideSection={section === "support" ? "case-operation" : undefined}
          fields={dialog.fields}
          onClose={() => setDialog(null)}
          onSubmit={(values) => execute({ ...dialog.command, ...values })}
        />
      )}
    </>
  );
}
