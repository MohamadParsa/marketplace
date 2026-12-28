import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, TextField } from "@mui/material";
import { ScheduleOutlined, NorthWestOutlined, PaymentsOutlined } from "@mui/icons-material";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader, Status, WorkMetrics } from "../../shared/components";
import { ChoiceField } from "../../shared/option-select";
import { EditorTabs } from "../../shared/editor-tabs";
import { WorkMenu } from "../../shared/workspace-layout";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { dateTime, labels } from "../../shared/format";
import { label, money, type Purchase, type VitrineOrderOrigin } from "../../../../../packages/commerce-client/types";
import { OrderOperationsPanel } from "./order-operations-panel";
import { PurchaseRequests, PurchaseHistory } from "./order-requests-panel";
import { PurchaseReview } from "../commerce/commerce-page";
import { OperationsPage } from "./operations-page";
import { SupplyOverduePanel } from "./supply-overdue-panel";
import { OrderProductImage, OrderSummary } from "./order-summary";
import { snapshotImageURL } from "../../../../../packages/commerce-client/presentation";
import { OrderProcurement } from "./procurement";
import { OrderRefundDialog } from "./order-refund-dialog";
import { OrderPrintButton } from "./order-print-button";

interface Row {vitrine?:VitrineOrderOrigin;id:string;number:string;customer:string;stores:string[];total_toman:string;order_status:string;payment_status:string;fulfillment_status:string;groups:number;created_at?:string;legacy:boolean;can_print_invoice?:boolean}
interface Page {items:Row[];stores:{id:string;name:string}[];vitrines:{id:string;name:string}[];total:number;page:number;size:number;queues?:{awaiting_supply:number;ready_to_ship:number;awaiting_payment:number}}
interface Detail {purchase?:Purchase & {customer_name?:string;customer_phone?:string};legacy:boolean;permissions:Record<string,boolean>;cancellation_action?:"cancel"|"request"}
function OrderOrigin({ vitrine }: { vitrine?: VitrineOrderOrigin }) {
  return <span><b>{vitrine?.name || "چریوا"}</b>{vitrine?.host&&<><br /><small dir="ltr">{vitrine.host}</small></>}</span>;
}
const choices=(values:string[])=>values.map(id=>({id,name:labels[id] ?? label(id)}));
const fa=(value:string)=>value.replace(/\d/g,d=>"۰۱۲۳۴۵۶۷۸۹"[Number(d)]);
const orderPath = (row: Row) => "/orders/" + encodeURIComponent(row.id);

function OrderMobileRow({row}: {row: Row}) {
  return <>
    <h3>سفارش {fa(row.number)}</h3>
    <p>{row.customer} · {money(row.total_toman)}</p>
    <div className="mobile-row-statuses">
      <span>سفارش <Status value={row.order_status}/></span>
      <span>پرداخت <Status value={row.payment_status}/></span>
      <span>مرسوله <Status value={row.fulfillment_status}/></span>
    </div>
    <small>{row.stores.join("، ")} · <OrderOrigin vitrine={row.vitrine}/></small>
    <Button component={Link} to={orderPath(row)} variant="outlined">جزئیات و اقدام‌های سفارش</Button>
  </>;
}

type WorkspaceLine = { name: string; image_url?: string; variant: string; store: string; quantity: number; unit_toman: string };

function OrderGridItems({ row }: { row: Row }) {
  const { authToken } = useWorkspace();
  const lines = useQuery({
    queryKey: ["order-workspace-items", authToken, row.id],
    queryFn: () => apiRequest<WorkspaceLine[]>(orderPath(row).replace("/orders/", "/backoffice/order-workspace/") + "?view=items", authToken),
    staleTime: 30_000,
  });
  if (lines.isPending) return <p role="status">در حال دریافت اقلام…</p>;
  if (lines.error) return <Alert severity="error" action={<Button onClick={() => void lines.refetch()}>تلاش مجدد</Button>}>{lines.error.message}</Alert>;
  if (!lines.data?.length) return <p>قلمی برای این سفارش ثبت نشده است.</p>;
  return <section aria-label={"اقلام سفارش " + fa(row.number)} className="order-items-inline">
    {lines.data.map((item, index) => {
      const image = snapshotImageURL(item.image_url, import.meta.env.VITE_API_BASE_URL ?? "");
      const name = item.name || "کالای ثبت‌شده";
      return <article key={index}>
        <OrderProductImage key={image} src={image} name={name} className="order-items-thumbnail" />
        <div className="order-items-copy">
          <strong>{name}</strong>
          {item.variant && <small>{item.variant}</small>}
          {item.store && <small>{item.store}</small>}
          <span>{item.quantity.toLocaleString("fa-IR")} عدد · هر واحد {money(item.unit_toman)}</span>
        </div>
      </article>;
    })}
  </section>;
}
const blankOrderFilters = { q:"", number:"", mobile:"", store:"", vitrine:"", from:"", to:"", order:"", payment:"", fulfillment:"" };
const filtersFromURL = (params: URLSearchParams) => Object.fromEntries(
  Object.keys(blankOrderFilters).map(key => [key, params.get(key) ?? ""]),
) as typeof blankOrderFilters;
const fulfillmentAliases: Record<string, string> = { "supply-confirmed": "تأمین تأییدشده", "order-processing": "در حال آماده‌سازی", "awaiting-shipment": "آمادهٔ ارسال" };
const fulfillmentStates = ["supply-confirmed", "order-processing", "awaiting-shipment", "awaiting-payment", "awaiting-supply", "supplied", "packing", "ready-to-ship", "awaiting-dispatch", "shipped", "delivered", "cancelled", "mixed", "on-hold"];
const paymentStates = ["unpaid", "pending", "paid", "paid-credit", "returned-to-wallet", "authorized", "failed", "gateway-error", "not-required"];

export function OrderWorkspaceList() {
  const { authToken, can } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const [draft, setDraft] = useState(() => filtersFromURL(params));
  const [searchOpen, setSearchOpen] = useState<"date" | "more">();
  const [dateError, setDateError] = useState("");
  useEffect(() => setDraft(filtersFromURL(params)), [params]);
  const tab = params.get("tab") === "supply" ? "supply" : "orders";
  const page = Math.max(0, Number(params.get("page")) || 0);
  const size = [10,20,50,100].includes(Number(params.get("size"))) ? Number(params.get("size")) : 20;
  const query = new URLSearchParams(params);
  query.delete("tab");
  query.set("page", String(page));
  query.set("size", String(size));
  const endpoint = "/backoffice/order-workspace";
  const url = endpoint + "?" + query;
  const data = useQuery({ queryKey: ["order-workspace-list", authToken, url], queryFn: () => apiRequest<Page>(url, authToken), placeholderData: previous => previous });
  const update = (changes: Record<string, string>) => {
    const next = new URLSearchParams(params);
    Object.entries(changes).forEach(([key, value]) => value ? next.set(key, value) : next.delete(key));
    setParams(next);
  };
  const submit = (values = draft) => {
    if (values.from && values.to && values.from > values.to) {
      setDateError("تاریخ شروع باید پیش از تاریخ پایان یا برابر با آن باشد.");
      return;
    }
    setDateError("");
    update({...values, q: values.q.trim(), page: "0", tab: ""});
  };
  const queue = (fulfillment: string) => {
    setDateError("");
    update({...blankOrderFilters, fulfillment: params.get("fulfillment") === fulfillment ? "" : fulfillment, page: "0", tab: ""});
  };
  const filtered = Object.values(filtersFromURL(params)).some(Boolean);
  const totals = data.data?.queues;
  const orderCount = (value?: number) => value?.toLocaleString("fa-IR") ?? "—";
  return <>
    <PageHeader title="سفارش و ارسال" description="پرداخت، تأمین و ارسال هر خرید در یک مسیر قابل پیگیری" areaNavigation={false}
      action={<div className="work-heading-actions">
        {can("support.tickets.manage", "support") && <Button component={Link} to="/support" variant="outlined">صف مرجوعی</Button>}
        {can("commerce.deposits.read") && <Button component={Link} to="/wallet-operations" variant="outlined">عملیات کیف پول</Button>}
      </div>}/>
    <WorkMetrics label="صف‌های سفارش" items={[
      { title: "در انتظار تأمین", value: orderCount(totals?.awaiting_supply), note: "پرداخت قطعی", icon: <ScheduleOutlined />, active: params.get("fulfillment") === "awaiting-supply", onClick: () => queue("awaiting-supply") },
      { title: "آماده‌سازی و ارسال", value: orderCount(totals?.ready_to_ship), note: "نیاز به ثبت ارسال", icon: <NorthWestOutlined />, active: params.get("fulfillment") === "ready-to-ship", onClick: () => queue("ready-to-ship") },
      { title: "در انتظار پرداخت", value: orderCount(totals?.awaiting_payment), note: "قابل پیگیری", icon: <PaymentsOutlined />, active: params.get("fulfillment") === "awaiting-payment", onClick: () => queue("awaiting-payment") },
    ]}/>
    <EditorTabs contained label="مدیریت سفارش‌ها" value={tab} onChange={value => {
      if (value === "shipments") navigate("/shipments");
      else update({tab: value === "orders" ? "" : value});
    }} panels={[
      {id:"orders",label:"همهٔ سفارش‌ها",content:tab === "orders" && <>
        {data.error && <Alert severity="error" action={<Button onClick={() => void data.refetch()}>تلاش مجدد</Button>}>{data.error.message}</Alert>}
        <DataTable compactToolbar loading={data.isFetching} refresh={() => data.refetch({throwOnError: true})}
          filters={<section className="order-list-filters">
            <form className="order-filter-bar" onSubmit={event => {event.preventDefault(); submit();}}>
              <TextField className="order-search" placeholder="شماره سفارش، نام یا شماره موبایل" size="small"
                value={draft.q} inputProps={{"aria-label": "جست‌وجوی سفارش", maxLength: 150}}
                onChange={event => setDraft({...draft, q: event.target.value})}/>
              <Button type="submit" variant="outlined">جست‌وجو</Button>
              <ChoiceField compact label="فروشگاه" clearLabel="همهٔ فروشگاه‌ها" value={draft.store}
                options={data.data?.stores ?? []} onChange={store => submit({...draft,store})}/>
              <ChoiceField compact label="اقدام فعلی" value={draft.fulfillment} clearLabel="همهٔ وضعیت‌ها"
                options={choices(fulfillmentStates).map(option => ({ ...option, name: fulfillmentAliases[option.id] ?? option.name }))} onChange={fulfillment => submit({...draft,fulfillment})}/>
              <Button type="button" variant="outlined" aria-expanded={searchOpen === "date"}
                onClick={() => setSearchOpen(current => current === "date" ? undefined : "date")}>بازهٔ تاریخ{(draft.from || draft.to) && " •"}</Button>
              <Button type="button" variant="outlined" aria-expanded={searchOpen === "more"}
                onClick={() => setSearchOpen(current => current === "more" ? undefined : "more")}>فیلترهای بیشتر{["number","mobile","order","payment","vitrine"].some(key => params.get(key)) && " •"}</Button>
              {filtered && <Button type="button" onClick={() => {setDateError("");setDraft(blankOrderFilters);setParams({});}}>پاک‌کردن</Button>}
            </form>
            {searchOpen && <form className="order-filter-extra" onSubmit={event => {event.preventDefault();submit();}}>
              {searchOpen === "date" ? <>
                <PersianDateField label="از تاریخ" value={draft.from} onChange={from => setDraft({...draft,from})}/>
                <PersianDateField label="تا تاریخ" value={draft.to} onChange={to => setDraft({...draft,to})}/>
              </> : <>
                <TextField label="شماره سفارش" value={draft.number} onChange={event => setDraft({...draft, number: event.target.value})}/>
                <TextField label="موبایل مشتری" value={draft.mobile} inputProps={{dir:"ltr",inputMode:"tel",maxLength:30}} onChange={event => setDraft({...draft, mobile: event.target.value})}/>
                <ChoiceField label="ویترین مبدأ" value={draft.vitrine} clearLabel="همهٔ ویترین‌ها" options={data.data?.vitrines ?? []} onChange={vitrine => setDraft({...draft,vitrine})}/>
                <ChoiceField label="وضعیت سفارش" value={draft.order} clearLabel="همهٔ وضعیت‌ها" options={choices(["placed","processing","completed","cancelled"])} onChange={order => setDraft({...draft,order})}/>
                <ChoiceField label="وضعیت پرداخت" value={draft.payment} clearLabel="همهٔ وضعیت‌ها" options={choices(paymentStates)} onChange={payment => setDraft({...draft,payment})}/>
              </>}
              <Button type="submit" variant="contained">اعمال فیلتر</Button>
            </form>}
            {dateError && <Alert severity="error">{dateError}</Alert>}
          </section>}
          rows={data.data?.items ?? []} searchable={false}
          empty={filtered ? "سفارشی با این فیلترها پیدا نشد." : "هنوز سفارشی ثبت نشده است."}
          mobileRow={row => <OrderMobileRow row={row}/>} detailsInActions rowDetails={row => <>
            <div className="order-row-context">
              <span>ویترین مبدأ <OrderOrigin vitrine={row.vitrine}/></span>
              <span>تاریخ ثبت <b>{row.created_at ? dateTime(row.created_at) : "—"}</b></span>
              <span>وضعیت سفارش <Status text={label(row.order_status)} value={row.order_status}/></span>
            </div>
            <OrderGridItems row={row}/>
          </>}
          selectionActions={ids => {
            const printable = ids.filter(id => data.data?.items.some(row => row.id === id && row.can_print_invoice));
            return <OrderPrintButton path={endpoint+"/invoices"} ids={printable}
              disabled={!ids.length || printable.length !== ids.length || ids.length > 50} label="چاپ فاکتور انتخاب‌ها"/>;
          }}
          columns={[
            {title:"سفارش / مشتری", render: row => <><Link className="order-number" to={orderPath(row)}>{fa(row.number)}</Link><small>{row.legacy ? "سابقهٔ قدیمی" : row.customer || "—"}</small></>},
            {title:"فروشگاه", render: row => <>{row.stores.join("، ") || "—"}{row.groups > 1 && <small>{row.groups.toLocaleString("fa-IR")} مرسوله</small>}</>},
            {title:"مبلغ سفارش", render: row => money(row.total_toman)},
            {title:"پرداخت", render: row => <Status value={row.payment_status} text={label(row.payment_status)}/>},
            {title:"اقدام فعلی", render: row => <Status value={row.fulfillment_status} text={label(row.fulfillment_status)}/>},
            {title:"عملیات", render: row => <Button component={Link} variant="outlined" size="small" to={orderPath(row)}>جزئیات</Button>},
            {title:"تاریخ ثبت", exportOnly:true, render: row => row.created_at ? dateTime(row.created_at) : "—"},
            {title:"ویترین مبدأ", exportOnly:true, render: row => row.vitrine?.name || "چریوا"},
            {title:"وضعیت سفارش", exportOnly:true, render: row => label(row.order_status)},
            {title:"تعداد مرسوله", exportOnly:true, render: row => row.groups},
          ]}
          remote={{
            filterKey: url,
            controls: {page,pages:Math.max(1,Math.ceil((data.data?.total ?? 0)/size)),size,total:data.data?.total ?? 0,setPage:n => update({page:String(n)}),setSize:n => update({size:String(n),page:"0"})},
            exportRows: async(ids,signal) => {
              const all:Row[] = [];
              for (let index = 0; ; index++) {
                if (signal?.aborted) throw new Error("دریافت خروجی لغو شد.");
                const next = new URLSearchParams(query);
                next.set("page",String(index));next.set("size","100");
                const result = await apiRequest<Page>(endpoint+"?"+next,authToken);
                all.push(...result.items);
                if (all.length >= result.total || !result.items.length) break;
              }
              return ids ? all.filter(row => ids.includes(row.id)) : all;
            },
          }}
        />
      </>},
      {id:"supply",label:"مهلت تأمین",content:tab === "supply" && <SupplyOverduePanel/>},
      {id:"shipments",label:"مرسوله‌ها",content:null},
    ]}/>
  </>;
}

export function OrderWorkspaceDetail(){
 const {id=""}=useParams();const {authToken,can}=useWorkspace();const cache=useQueryClient();const [params,setParams]=useSearchParams();
 const [busy,setBusy]=useState(false),[error,setError]=useState("");const running=useRef(false),pending=useRef<{signature:string;key:string}>();
 const [cancellation,setCancellation]=useState<{ reason:string; version:number; action:"cancel"|"request" }>();
 const [notice,setNotice]=useState("");
 const [refundOpen,setRefundOpen]=useState(false);
 const query=useQuery({queryKey:["order-workspace-detail",authToken,id],queryFn:()=>apiRequest<Detail>(`/backoffice/order-workspace/${encodeURIComponent(id)}`,authToken)});
 const p=query.data?.purchase;
 async function refresh() {
   await Promise.all([
     query.refetch(),
     cache.invalidateQueries({queryKey:["order-workspace-list"]}),
     cache.invalidateQueries({queryKey:["workspace"]}),
   ]);
 }
 async function submit(cancel:boolean,reason:string){
   if(!p||running.current)return;
   const input={id:p.id,version:cancel ? cancellation?.version ?? p.version : p.version,reason,
     ...(cancel ? {action:"cancel-or-request"} : {})};
   const signature=JSON.stringify({cancel,...input});
   if(pending.current?.signature!==signature)pending.current={signature,key:crypto.randomUUID()};
   running.current=true;
   setBusy(true);
   setError("");
   setNotice("");
   try {
     const result=await apiRequest<Purchase>(`/backoffice/commerce/orders/${cancel?"cancel":"confirm"}`,authToken,input,pending.current.key);
     pending.current=undefined;
     if(cancel){
       setCancellation(undefined);
       if(result.status==="cancelled")setNotice("سفارش لغو شد.");
       else {
         setNotice("درخواست لغو یا مرجوعی ثبت شد. از همین بخش آن را پیگیری کنید.");
         setParams(current=>{const next=new URLSearchParams(current);next.set("tab","requests");return next;});
       }
     }
     await refresh();
   }catch(e){setError(e instanceof Error?e.message:"عملیات انجام نشد.");}finally{running.current=false;setBusy(false);}
 }
 if(query.isPending)return <p role="status">دریافت جزئیات سفارش…</p>;
 if(query.error)return <Alert severity="error" action={<Button onClick={()=>void query.refetch()}>تلاش مجدد</Button>}>{query.error.message}</Alert>;
 if(query.data?.legacy)return <><Alert severity="info">سابقهٔ قدیمی؛ این رکورد خرید جدید یا تلاش پرداخت ساختگی ندارد.</Alert><OperationsPage section="orders"/></>;
 if(!p)return <Alert severity="warning">سفارش پیدا نشد.</Alert>;
 const chosen=params.get("tab")??(id!==p.id&&id!==p.number?"operations":"summary");
 const canReadProcurement=!!query.data?.permissions["procurement.read"];
 const cancellationAction=query.data?.cancellation_action;
 const tab=["summary","payment","operations","requests","history",...(canReadProcurement?["procurement"]:[])].includes(chosen)?chosen:"summary";
 const related = [
   ...(can("support.tickets.manage", "support") ? [{label:"تیکت‌های این سفارش",to:"/support-tickets?q=" + encodeURIComponent(p.number)}] : []),
   ...(query.data?.permissions["commerce.refunds.resolve"] ? [{label:"صف بازپرداخت و انتقال",to:"/wallet-operations"}] : []),
   ...(can("finance.read", "finance") ? [{label:"گردش مالی این سفارش",to:"/finance-report?order=" + encodeURIComponent(p.number)}] : []),
   {label:"به‌روزرسانی وضعیت",run:()=>void refresh()},
 ];
 return <><PageHeader title={`سفارش ${fa(p.number)}`} areaNavigation={false}
   description={`${p.customer_name??"مشتری"} · ${p.created_at && Number.isFinite(Date.parse(p.created_at)) ? dateTime(p.created_at) : "تاریخ ثبت نشده"}`}
   action={<div className="work-row-actions">
     <Button variant="outlined" component={Link} to="/orders">بازگشت به سفارش‌ها</Button>
     {p.can_print_invoice && <OrderPrintButton path={`/backoffice/order-workspace/${encodeURIComponent(p.id)}/invoice`} label="چاپ فاکتور"/>}
     {p.confirmed_at && query.data?.permissions["commerce.refunds.resolve"] && <Button variant="outlined" onClick={()=>setRefundOpen(true)}>استرداد</Button>}
     {cancellationAction && <Button variant="outlined" color="error" disabled={busy}
       onClick={()=>{setError("");setCancellation({reason:"",version:p.version,action:cancellationAction});}}>لغو سفارش</Button>}
     <WorkMenu label="پیگیری سفارش" items={related}/>
   </div>}/>{error&&!cancellation&&<Alert severity="error">{error}</Alert>}
 {notice&&<Alert severity="success">{notice}</Alert>}
 {refundOpen&&<OrderRefundDialog key={p.id} purchase={p.id} token={authToken} onClose={()=>setRefundOpen(false)} onChanged={refresh}/>}
 {p.status==="cancelled"&&p.reason&&<Alert severity="info">دلیل لغو سفارش: {p.reason}</Alert>}
 {cancellation&&<Dialog open fullWidth maxWidth="sm" onClose={()=>{if(!busy)setCancellation(undefined);}}>
   <form onSubmit={event=>{event.preventDefault();if(cancellation.reason.trim())void submit(true,cancellation.reason.trim());}}>
     <DialogTitle>لغو سفارش {fa(p.number)}</DialogTitle>
     <DialogContent>
       <Stack spacing={2} sx={{pt:1}}>
         {cancellation.action==="request" ? <Alert severity="info">این سفارش به رسیدگی موردی نیاز دارد. برای اقلام ارسال‌شده پروندهٔ مرجوعی باز می‌شود و بازپرداخت پس از رسیدگی انجام می‌شود.</Alert> :
          p.confirmed_at ? <Alert severity="warning">سفارش لغو و موجودی آزاد می‌شود. در صورت دریافت وجه، بازپرداخت در کیف پول مشتری ثبت می‌شود.</Alert> :
          <Alert severity="warning">سفارش و رزروهای آن لغو می‌شوند و امکان ادامهٔ پرداخت بسته می‌شود.</Alert>}
         <TextField autoFocus required multiline minRows={3} label="دلیل لغو سفارش" value={cancellation.reason}
           disabled={busy} inputProps={{maxLength:1000}} onChange={event=>setCancellation({...cancellation,reason:event.target.value})}/>
         {error&&<Alert severity="error">{error}</Alert>}
       </Stack>
     </DialogContent>
     <DialogActions>
       <Button disabled={busy} onClick={()=>setCancellation(undefined)}>بازگشت</Button>
       <Button type="submit" variant="contained" color="error" disabled={busy||!cancellation.reason.trim()}>
         {busy ? "در حال ثبت…" : cancellation.action==="request" ? "ثبت درخواست" : "تأیید لغو"}
       </Button>
     </DialogActions>
   </form>
 </Dialog>}
 {p.replacement_for&&<Alert severity="info" sx={{mb:2}}>جایگزین سفارش <Link to={"/orders/"+encodeURIComponent(p.replacement_for)}>{fa(p.replacement_for)}</Link> · بدون دریافت وجه از مشتری</Alert>}
 <div className="work-record-overview">
   <dl className="work-record-facts">
     <div><dt>اقدام فعلی</dt><dd><Status value={p.fulfillment_status??""} text={label(p.fulfillment_status??"")}/></dd></div>
     <div><dt>پرداخت</dt><dd><Status value={p.payment_status} text={label(p.payment_status)}/></dd></div>
     <div><dt>وضعیت سفارش</dt><dd><Status value={p.order_status} text={label(p.order_status)}/></dd></div>
     <div><dt>ویترین مبدأ</dt><dd><OrderOrigin vitrine={p.vitrine}/></dd></div>
   </dl>
 </div>
 <EditorTabs contained label="جزئیات سفارش" value={tab} onChange={value=>{const next=new URLSearchParams(params);next.set("tab",value);setParams(next);}} panels={[
  {id:"summary",label:"خلاصه و اقلام",content:<OrderSummary purchase={p}/>},
  {id:"payment",label:"پرداخت‌ها",content:<PurchaseReview mode="payment" purchase={p} token={authToken} canReadDeposits={!!query.data?.permissions["commerce.deposits.read"]} allowed={!!query.data?.permissions["commerce.orders.confirm"]} busy={busy} submit={(cancel,reason)=>void submit(cancel,reason)}/>},
  {id:"operations",label:"عملیات و مرسوله‌ها",content:<Stack spacing={2}>{p.order_ids.map(order=><OrderOperationsPanel key={order} id={order} onChanged={refresh}/>)}</Stack>},
  {id:"requests",label:"درخواست‌ها و استرداد",content:<><PurchaseRequests key={p.id+":"+p.version} id={p.id} onChanged={refresh}/>{query.data?.permissions["commerce.refunds.resolve"]&&<Button component={Link} to="/wallet-operations">رسیدگی انتقال‌های بانکی در صف مالی</Button>}</>},
  {id:"history",label:"تاریخچه",content:<PurchaseHistory id={p.id} version={p.version}/>},
  ...(canReadProcurement?[{id:"procurement",label:"قیمت خرید و بهای تأمین",content:<OrderProcurement purchase={p.id}/>}]:[]),
 ]}/></>;
}
