import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Stack, TextField } from "@mui/material";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { FilterPanel } from "../../shared/filter-panel";
import { ChoiceField } from "../../shared/option-select";
import { EditorTabs } from "../../shared/editor-tabs";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { dateTime } from "../../shared/format";
import { label, money, type Purchase, type VitrineOrderOrigin } from "../../../../../packages/commerce-client/types";
import { OrderOperationsPanel } from "./order-operations-panel";
import { PurchaseRequests, PurchaseHistory } from "./order-requests-panel";
import { PurchaseReview } from "../commerce/commerce-page";
import { OperationsPage } from "./operations-page";
import { SupplyOverduePanel } from "./supply-overdue-panel";
import { OrderSummary } from "./order-summary";
import { OrderProcurement } from "./procurement";
import { OrderPrintButton } from "./order-print-button";

interface Row {vitrine?:VitrineOrderOrigin;id:string;number:string;customer:string;stores:string[];total_toman:string;order_status:string;payment_status:string;fulfillment_status:string;groups:number;created_at?:string;legacy:boolean;can_print_invoice?:boolean}
interface Page {items:Row[];stores:{id:string;name:string}[];vitrines:{id:string;name:string}[];total:number;page:number;size:number}
interface Detail {purchase?:Purchase & {customer_name?:string;customer_phone?:string};legacy:boolean;permissions:Record<string,boolean>}
function OrderOrigin({ vitrine }: { vitrine?: VitrineOrderOrigin }) {
  return <span><b>{vitrine?.name || "چریوا"}</b>{vitrine?.host&&<><br /><small dir="ltr">{vitrine.host}</small></>}</span>;
}
const choices=(values:string[])=>values.map(id=>({id,name:label(id)}));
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

type WorkspaceLine = { name: string; variant: string; store: string; quantity: number; unit_toman: string };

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
    {lines.data.map((item, index) => <article key={index}>
      <strong>{item.name || "کالای ثبت‌شده"}</strong>
      {item.variant && <small>{item.variant}</small>}
      {item.store && <small>{item.store}</small>}
      <span>{item.quantity.toLocaleString("fa-IR")} عدد · هر واحد {money(item.unit_toman)}</span>
    </article>)}
  </section>;
}
const blankOrderFilters = { q:"", number:"", mobile:"", store:"", vitrine:"", from:"", to:"", order:"", payment:"", fulfillment:"" };
const filtersFromURL = (params: URLSearchParams) => Object.fromEntries(
  Object.keys(blankOrderFilters).map(key => [key, params.get(key) ?? ""]),
) as typeof blankOrderFilters;

export function OrderWorkspaceList(){
 const {authToken,can}=useWorkspace();const [params,setParams]=useSearchParams();
 const [draft,setDraft]=useState(() => filtersFromURL(params));
 useEffect(() => setDraft(filtersFromURL(params)), [params]);
 const [dateError, setDateError] = useState("");
 const tab = params.get("tab") === "supply" ? "supply" : "orders";
 const page=Math.max(0,Number(params.get("page"))||0),size=[10,20,50,100].includes(Number(params.get("size")))?Number(params.get("size")):20;
 const query=new URLSearchParams(params);query.delete("tab");query.set("page",String(page));query.set("size",String(size));
 const url="/backoffice/order-workspace?"+query;
 const data=useQuery({queryKey:["order-workspace-list",authToken,url],queryFn:()=>apiRequest<Page>(url,authToken),enabled:tab==="orders",placeholderData:previous=>previous});
 const update=(changes:Record<string,string>)=>{const next=new URLSearchParams(params);Object.entries(changes).forEach(([key,value])=>value?next.set(key,value):next.delete(key));setParams(next);};
 const applyFilters = () => {
    if (draft.from && draft.to && draft.from > draft.to) {
      setDateError("تاریخ شروع باید پیش از تاریخ پایان یا برابر با آن باشد.");
      return;
    }
    setDateError("");
    update({...draft,page:"0"});
 };
 return <><PageHeader title="سفارش‌ها" description="خریدها، پرداخت‌ها و وضعیت عملیات مرسوله‌ها"
    />
 <EditorTabs label="مدیریت سفارش‌ها" value={tab} onChange={value=>update({tab:value==="orders"?"":value})} panels={[
 {id:"orders",label:"فهرست سفارش‌ها",content:<>
  {data.error&&<Alert severity="error" action={<Button onClick={()=>void data.refetch()}>تلاش مجدد</Button>}>{data.error.message}</Alert>}
  {data.isFetching&&<p role="status">دریافت فهرست سفارش‌ها…</p>}
  <DataTable
          refresh={() => data.refetch({ throwOnError: true })}
          filters={
            <section className="order-filter-shell">
              <form className="compact-editor-grid order-primary-filters" onSubmit={event => {event.preventDefault(); applyFilters();}}>
                <TextField size="small" label="شماره سفارش" value={draft.number} onChange={event=>setDraft({...draft,number:event.target.value})} />
                <TextField size="small" label="نام مشتری یا عبارت جست‌وجو" value={draft.q} onChange={event=>setDraft({...draft,q:event.target.value})} />
                <TextField size="small" label="موبایل مشتری" value={draft.mobile} inputProps={{dir:"ltr",inputMode:"tel",maxLength:30}} onChange={event=>setDraft({...draft,mobile:event.target.value})} />
                <div className="quick-status-links">
                  <Button type="submit" variant="contained">اعمال فیلتر</Button>
                  <Button onClick={()=>{setDateError("");setDraft(blankOrderFilters);setParams({});}}>پاک‌کردن</Button>
                </div>
              </form>
              <div className="quick-status-links" role="group" aria-label="فیلتر سریع عملیات">
              {choices(["awaiting-supply","packing","shipped"]).map(option=><Button key={option.id} size="small" variant={params.get("fulfillment")===option.id?"contained":"outlined"}
                aria-pressed={params.get("fulfillment")===option.id} onClick={()=>{
                  const fulfillment=params.get("fulfillment")===option.id?"":option.id;
                  update({fulfillment,page:"0"});
                }}>{option.name}</Button>)}
              {can("commerce.deposits.read")&&<Button size="small" component={Link} to="/wallet-operations">عملیات کیف پول</Button>}
              </div>
              {dateError && <Alert severity="error">{dateError}</Alert>}
              <FilterPanel title="فیلترهای پیشرفته" onSearch={applyFilters}><div className="compact-editor-grid order-advanced-filters">
             <PersianDateField label="از تاریخ" value={draft.from} onChange={from=>setDraft({...draft,from})}/>
             <PersianDateField label="تا تاریخ" value={draft.to} onChange={to=>setDraft({...draft,to})}/>
             <ChoiceField label="ویترین مبدأ" value={draft.vitrine} clearLabel="همه ویترین‌ها" options={data.data?.vitrines??[]} onChange={vitrine=>setDraft({...draft,vitrine})}/>
             <ChoiceField label="فروشگاه" value={draft.store} clearLabel="همه فروشگاه‌ها" options={data.data?.stores??[]} onChange={store=>setDraft({...draft,store})}/>
             <ChoiceField label="وضعیت سفارش" value={draft.order} clearLabel="همه وضعیت‌ها" options={choices(["placed","processing","completed","cancelled"])} onChange={order=>setDraft({...draft,order})}/>
             <ChoiceField label="وضعیت پرداخت" value={draft.payment} clearLabel="همه وضعیت‌ها" options={choices(["unpaid","pending","paid","paid-credit","returned-to-wallet","authorized","failed","gateway-error","not-required"])} onChange={payment=>setDraft({...draft,payment})}/>
             <ChoiceField label="وضعیت عملیات" value={draft.fulfillment} clearLabel="همه مراحل" options={choices(["awaiting-payment","awaiting-supply","supplied","packing","shipped","delivered","cancelled","mixed","on-hold"])} onChange={fulfillment=>setDraft({...draft,fulfillment})}/>
            </div></FilterPanel></section>
          } rows={data.data?.items??[]} searchable={false} mobileRow={row=><OrderMobileRow row={row}/>} rowDetails={row=><OrderGridItems row={row}/>} selectionActions={ids=>{
    const printable=ids.filter(id=>data.data?.items.some(row=>row.id===id&&row.can_print_invoice));
    return <OrderPrintButton path="/backoffice/order-workspace/invoices" ids={printable}
      disabled={!ids.length||printable.length!==ids.length||ids.length>50} label="چاپ فاکتور انتخاب‌ها"/>;
  }} columns={[
   {title:"شماره سفارش",render:r=><Link to={`/orders/${encodeURIComponent(r.id)}`}>{fa(r.number)}{r.legacy?" · سابقه قدیمی":""}</Link>},
   {title:"تاریخ ثبت",render:r=>r.created_at?dateTime(r.created_at):"—"},{title:"مشتری",render:r=>r.customer},{title:"ویترین مبدأ",render:r=><OrderOrigin vitrine={r.vitrine}/>},{title:"فروشگاه / مرسوله",render:r=>r.stores.join("، ")+" · "+r.groups.toLocaleString("fa-IR")},
   {title:"مبلغ",render:r=>money(r.total_toman)},{title:"سفارش",render:r=>label(r.order_status)},{title:"پرداخت",render:r=>label(r.payment_status)},{title:"عملیات",render:r=>label(r.fulfillment_status)},
   {title:"مشاهده",render:r=><Button component={Link} variant="outlined" size="small" to={`/orders/${encodeURIComponent(r.id)}`}>مشاهده</Button>},
  ]} remote={{filterKey:url,controls:{page,pages:Math.max(1,Math.ceil((data.data?.total??0)/size)),size,total:data.data?.total??0,setPage:n=>update({page:String(n)}),setSize:n=>update({size:String(n),page:"0"})},exportRows:async(ids,signal)=>{let all:Row[]=[];let index=0;while(true){if(signal?.aborted)throw new Error("دریافت خروجی لغو شد.");const next=new URLSearchParams(query);next.set("page",String(index++));next.set("size","100");const result=await apiRequest<Page>("/backoffice/order-workspace?"+next,authToken);all.push(...result.items);if(all.length>=result.total||!result.items.length)break;}return ids?all.filter(row=>ids.includes(row.id)):all;}}}/>
 </>},
 {id:"supply",label:"صف مهلت تأمین",content:tab==="supply"?<SupplyOverduePanel/>:null},
 ]}/>
 </>;
}

export function OrderWorkspaceDetail(){
 const {id=""}=useParams();const {authToken,can}=useWorkspace();const cache=useQueryClient();const [params,setParams]=useSearchParams();
 const [busy,setBusy]=useState(false),[error,setError]=useState("");const running=useRef(false),pending=useRef<{signature:string;key:string}>();
 const query=useQuery({queryKey:["order-workspace-detail",authToken,id],queryFn:()=>apiRequest<Detail>(`/backoffice/order-workspace/${encodeURIComponent(id)}`,authToken)});
 const p=query.data?.purchase;
 async function refresh() {
   await Promise.all([
     query.refetch(),
     cache.invalidateQueries({queryKey:["order-workspace-list"]}),
     cache.invalidateQueries({queryKey:["workspace"]}),
   ]);
 }
 async function submit(cancel:boolean,reason:string){if(!p||running.current)return;const input={id:p.id,version:p.version,reason};const signature=JSON.stringify({cancel,...input});if(pending.current?.signature!==signature)pending.current={signature,key:crypto.randomUUID()};running.current=true;setBusy(true);setError("");try{await apiRequest(`/backoffice/commerce/orders/${cancel?"cancel":"confirm"}`,authToken,input,pending.current.key);pending.current=undefined;await refresh();}catch(e){setError(e instanceof Error?e.message:"عملیات انجام نشد.");}finally{running.current=false;setBusy(false);}}
 if(query.isPending)return <p role="status">دریافت جزئیات سفارش…</p>;
 if(query.error)return <Alert severity="error" action={<Button onClick={()=>void query.refetch()}>تلاش مجدد</Button>}>{query.error.message}</Alert>;
 if(query.data?.legacy)return <><Alert severity="info">سابقهٔ قدیمی؛ این رکورد خرید جدید یا تلاش پرداخت ساختگی ندارد.</Alert><OperationsPage section="orders"/></>;
 if(!p)return <Alert severity="warning">سفارش پیدا نشد.</Alert>;
 const chosen=params.get("tab")??(id!==p.id&&id!==p.number?"operations":"summary");
 const canReadProcurement=!!query.data?.permissions["procurement.read"];
 const tab=["summary","payment","operations","requests","history",...(canReadProcurement?["procurement"]:[])].includes(chosen)?chosen:"summary";
 return <><PageHeader title={`سفارش ${fa(p.number)}`} description={`${p.customer_name??"مشتری"} · ${p.created_at && Number.isFinite(Date.parse(p.created_at)) ? dateTime(p.created_at) : "تاریخ ثبت نشده"}`}/><Stack direction="row" spacing={1} mb={2}><Button component={Link} to="/orders">بازگشت به سفارش‌ها</Button><Button onClick={()=>void refresh()}>به‌روزرسانی وضعیت</Button>{p.can_print_invoice&&<OrderPrintButton path={`/backoffice/order-workspace/${encodeURIComponent(p.id)}/invoice`} label="چاپ فاکتور"/>}</Stack>{error&&<Alert severity="error">{error}</Alert>}
 {p.replacement_for&&<Alert severity="info" sx={{mb:2}}>جایگزین سفارش <Link to={"/orders/"+encodeURIComponent(p.replacement_for)}>{fa(p.replacement_for)}</Link> · بدون دریافت وجه از مشتری</Alert>}
 <nav className="quick-status-links" aria-label="پیگیری سفارش">
  {can("support.tickets.manage", "support") && <Button component={Link} to={"/support-tickets?q=" + encodeURIComponent(p.number)}>تیکت‌های این سفارش</Button>}
  {query.data?.permissions["commerce.refunds.resolve"] && <Button component={Link} to="/wallet-operations">صف بازپرداخت و انتقال</Button>}
 </nav>
 <div className="order-stage-summary"><span>ویترین مبدأ <OrderOrigin vitrine={p.vitrine}/></span><span>سفارش: <b>{label(p.order_status)}</b></span><span>پرداخت: <b>{label(p.payment_status)}</b></span><span>عملیات: <b>{label(p.fulfillment_status??"")}</b></span></div>
 <EditorTabs label="جزئیات سفارش" value={tab} onChange={value=>{const next=new URLSearchParams(params);next.set("tab",value);setParams(next);}} panels={[
  {id:"summary",label:"خلاصه و اقلام",content:<OrderSummary purchase={p}/>},
  {id:"payment",label:"پرداخت‌ها",content:<PurchaseReview mode="payment" purchase={p} token={authToken} canReadDeposits={!!query.data?.permissions["commerce.deposits.read"]} allowed={!!query.data?.permissions["commerce.orders.confirm"]} busy={busy} submit={(cancel,reason)=>void submit(cancel,reason)}/>},
  {id:"operations",label:"عملیات و مرسوله‌ها",content:<Stack spacing={2}>{p.order_ids.map(order=><OrderOperationsPanel key={order} id={order} onChanged={refresh}/>)}</Stack>},
  {id:"requests",label:"درخواست‌ها و استرداد",content:<><PurchaseRequests id={p.id} onChanged={refresh}/>{query.data?.permissions["commerce.refunds.resolve"]&&<Button component={Link} to="/wallet-operations">رسیدگی انتقال‌های بانکی در صف مالی</Button>}</>},
  {id:"history",label:"تاریخچه",content:<PurchaseHistory id={p.id} version={p.version}/>},
  ...(canReadProcurement?[{id:"procurement",label:"قیمت خرید و بهای تأمین",content:<OrderProcurement purchase={p.id}/>}]:[]),
 ]}/></>;
}
