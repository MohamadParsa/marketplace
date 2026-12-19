import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, TextField } from "@mui/material";
import { Inventory2Outlined, LocalShippingOutlined, ScheduleOutlined } from "@mui/icons-material";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader, Status, WorkMetrics } from "../../shared/components";
import { ChoiceField } from "../../shared/option-select";
import { WorkNavigation } from "../../shared/workspace-layout";
import { dateTime, number } from "../../shared/format";
import { label, type OrderOperations } from "../../../../../packages/commerce-client/types";
import { OperationsPage } from "./operations-page";
import { OrderOperationsPanel } from "./order-operations-panel";
import { SellerOrderPrintButtons } from "./order-print-button";

interface Row {
  id: string;
  number: string;
  purchase_id: string;
  purchase_number: string;
  store_name: string;
  status: string;
  order_status: string;
  payment_status: string;
  shipping_name: string;
  quantity: number;
  started_at: string;
}
interface Page {
  items: Row[];
  stores: {id:string;name:string}[];
  queues?: {preparation:number;dispatch:number;dispatched:number};
  total: number;
}
const stages = [
  ["preparation", "در حال تأمین و آماده‌سازی"],
  ["dispatch", "نیازمند ثبت ارسال"],
  ["supplied", "تأمین‌شده"],
  ["packing", "در حال بسته‌بندی"],
  ["shipped", "ارسال‌شده"],
  ["delivered", "تحویل‌شده"],
  ["cancelled", "لغوشده"],
  ["on-hold", "توقف تأمین"],
  ["supply-exception", "عدم تأمین"],
  ["refund-pending", "در انتظار بازپرداخت"],
] as const;
const fa = (value: string) => value.replace(/\d/g,d=>"۰۱۲۳۴۵۶۷۸۹"[Number(d)]);
const shipmentURL = (id: string) => "/shipments/" + encodeURIComponent(id);

export function ShipmentWorkspace() {
  const {authToken,surface} = useWorkspace();
  const [params,setParams] = useSearchParams();
  const search = params.get("q") ?? "";
  const store = params.get("store") ?? "";
  const status = params.get("status") ?? "";
  const [draft,setDraft] = useState(search);
  useEffect(() => setDraft(search), [search]);
  const page = Math.max(0,Number(params.get("page")) || 0);
  const size = [10,20,50,100].includes(Number(params.get("size"))) ? Number(params.get("size")) : 20;
  const endpoint = "/" + surface + "/shipments";
  const request = new URLSearchParams({q:search,store,status,page:String(page),size:String(size)});
  const url = endpoint + "?" + request;
  const data = useQuery({queryKey:["shipments",authToken,url],queryFn:() => apiRequest<Page>(url,authToken),placeholderData:previous => previous});
  const update = (changes: Record<string,string>) => {
    const next = new URLSearchParams(params);
    Object.entries(changes).forEach(([key,value]) => value ? next.set(key,value) : next.delete(key));
    setParams(next);
  };
  const filtered = !!(search || store || status && status !== "all");
  const totals = data.data?.queues;
  const metricValue = (count?: number) => count === undefined ? "—" : number(count);
  const queue = (value: string) => update({status:status === value ? "" : value,page:"0"});
  return <>
    <PageHeader title="مرسوله‌ها" description="آماده‌سازی، ثبت شناسهٔ ارسال و پیگیری تحویل هر بسته"
      action={<Button component={Link} to="/orders" variant="outlined">فهرست سفارش‌ها</Button>}/>
    <WorkMetrics label="صف مرسوله‌ها" items={[
      {title:"در حال آماده‌سازی",value:metricValue(totals?.preparation),icon:<Inventory2Outlined/>,active:status==="preparation",onClick:()=>queue("preparation")},
      {title:"نیازمند ثبت ارسال",value:metricValue(totals?.dispatch),icon:<ScheduleOutlined/>,active:status==="dispatch",onClick:()=>queue("dispatch")},
      {title:"ارسال‌شده",value:metricValue(totals?.dispatched),icon:<LocalShippingOutlined/>,active:status==="shipped",onClick:()=>queue("shipped")},
    ]}/>
    {data.error && <Alert severity="error" action={<Button onClick={()=>void data.refetch()}>تلاش مجدد</Button>}>{data.error.message}</Alert>}
    <DataTable compactToolbar loading={data.isFetching} refresh={() => data.refetch({throwOnError:true})}
      intro={<WorkNavigation label="نماهای مرسوله" items={[
        {label:"مرسوله‌های فعال",to:"/shipments",current:status !== "all" && status !== "delivered" && status !== "cancelled"},
        {label:"همه، همراه تاریخچه",to:"/shipments?status=all",current:["all","delivered","cancelled"].includes(status)},
      ]}/>}
      filters={<form className="work-filter-bar" onSubmit={event => {event.preventDefault();update({q:draft.trim(),page:"0"});}}>
        <TextField placeholder="شماره مرسوله، سفارش یا نام فروشگاه" inputProps={{"aria-label":"جست‌وجوی مرسوله",maxLength:150}} value={draft} onChange={event => setDraft(event.target.value)}/>
        <Button type="submit" variant="outlined">جست‌وجو</Button>
        {(data.data?.stores.length ?? 0) > 1 && <ChoiceField compact label="فروشگاه" clearLabel="همهٔ فروشگاه‌ها" value={store}
          options={data.data?.stores ?? []} onChange={value => update({store:value,page:"0"})}/>}
        <ChoiceField compact label="مرحله مرسوله" clearLabel="همهٔ مراحل فعال" value={status}
          options={[{id:"all",name:"همه، همراه تاریخچه"},...stages.map(([id,name])=>({id,name}))]}
          onChange={value => update({status:value,page:"0"})}/>
        {filtered && <Button onClick={()=>{setDraft("");setParams({});}}>پاک‌کردن</Button>}
      </form>}
      rows={data.data?.items ?? []} searchable={false}
      empty={filtered ? "مرسوله‌ای با این فیلترها پیدا نشد." : "هنوز مرسوله‌ای در این نما وجود ندارد."}
      mobileRow={row => <>
        <h3><Link to={shipmentURL(row.id)}>مرسوله {fa(row.number)}</Link> · سفارش {fa(row.purchase_number)}</h3>
        <p>{row.store_name} · {row.shipping_name} · {number(row.quantity)} قلم</p>
        <div className="mobile-row-statuses"><Status value={row.status} text={label(row.status)}/><Status value={row.payment_status} text={label(row.payment_status)}/></div>
        <Button component={Link} variant="outlined" to={shipmentURL(row.id)}>باز کردن مرسوله</Button>
      </>}
      columns={[
        {title:"مرسوله / سفارش",render:row => <><Link className="order-number" to={shipmentURL(row.id)}>{fa(row.number)}</Link><small>سفارش {fa(row.purchase_number)}</small></>},
        {title:"فروشگاه",render:row => row.store_name || "—"},
        {title:"روش ارسال",render:row => <>{row.shipping_name || "—"}<small>{number(row.quantity)} قلم</small></>},
        {title:"پرداخت",render:row => <Status value={row.payment_status} text={label(row.payment_status)}/>},
        {title:"اقدام فعلی",render:row => <Status value={row.status} text={label(row.status)}/>},
        {title:"عملیات",render:row => <Button component={Link} variant="outlined" to={shipmentURL(row.id)}>{row.status === "packing" ? "ثبت ارسال" : "باز کردن مرسوله"}</Button>},
        {title:"شروع پردازش",exportOnly:true,render:row => dateTime(row.started_at)},
      ]}
      remote={{
        filterKey:url,
        controls:{page,pages:Math.max(1,Math.ceil((data.data?.total ?? 0)/size)),size,total:data.data?.total ?? 0,setPage:n=>update({page:String(n)}),setSize:n=>update({size:String(n),page:"0"})},
        exportRows:async(ids,signal)=>{
          const rows: Row[] = [];
          const next = new URLSearchParams(request);
          next.set("size","100");
          for(let index=0;;index++){
            if(signal?.aborted)throw new Error("دریافت خروجی لغو شد.");
            next.set("page",String(index));
            const result = await apiRequest<Page>(endpoint+"?"+next,authToken);
            rows.push(...result.items);
            if(rows.length>=result.total || !result.items.length)break;
          }
          return ids ? rows.filter(row=>ids.includes(row.id)) : rows;
        },
      }}
    />
  </>;
}

export function SellerOrderRecord() {
  const { id } = useParams();
  const { state } = useWorkspace();
  const legacy = state.orders?.some(order => order.id === id && !order.checkout_id);
  return legacy ? <OperationsPage section="orders"/> : <ShipmentWorkspaceDetail orderRecord/>;
}

export function ShipmentWorkspaceDetail({ orderRecord = false }: {orderRecord?: boolean}) {
  const {id=""} = useParams();
  const {authToken,surface} = useWorkspace();
  const query = useQuery({queryKey:["shipment-detail",authToken,surface,id],queryFn:() => apiRequest<{number:string;can_print?:boolean;operations:OrderOperations}>("/"+surface+shipmentURL(id),authToken)});
  if(query.isPending)return <p role="status">دریافت مرسوله…</p>;
  if(query.error)return <Alert severity="error" action={<Button onClick={()=>void query.refetch()}>تلاش مجدد</Button>}>{query.error.message}</Alert>;
  const {operations,number:shipmentNumber,can_print} = query.data;
  if (orderRecord) return <>
    <PageHeader title={"سفارش " + fa(operations.purchase_number)}
      description={operations.store_name + " · " + fa(String((operations.items ?? []).reduce((total, item) => total + item.quantity, 0))) + " عدد"}
      areaNavigation={false} action={<div className="work-row-actions">
        <Button component={Link} to="/" variant="outlined">کارهای امروز</Button>
        <Button component={Link} to="/orders" variant="outlined">فهرست سفارش‌ها</Button>
        <Button component={Link} to={"/finance-report?order=" + encodeURIComponent(id)} variant="outlined">گردش مالی</Button>
        {can_print && <SellerOrderPrintButtons id={id}/>}
      </div>}/>
    <OrderOperationsPanel id={id} inOrderRecord onChanged={async () => { await query.refetch(); }}/>
  </>;
  return <>
    <PageHeader title={"مرسوله "+fa(shipmentNumber)} description={"سفارش "+fa(operations.purchase_number)+" · "+operations.store_name}
      action={<><Button variant="outlined" component={Link} to="/shipments">بازگشت به مرسوله‌ها</Button>
        <Button variant="outlined" component={Link} to={"/orders/"+encodeURIComponent(surface==="seller"?id:operations.purchase_id)}>جزئیات سفارش</Button>
        {surface==="seller" && can_print && <SellerOrderPrintButtons id={id}/>}</>}/>
    <div className="work-record-overview">
      <dl className="work-record-facts"><div><dt>اقدام فعلی</dt><dd><Status value={operations.status} text={label(operations.status)}/></dd></div>
        <div><dt>روش ارسال</dt><dd>{operations.shipping_name || "—"}</dd></div>
        <div><dt>پرداخت</dt><dd><Status value={operations.payment_status} text={label(operations.payment_status)}/></dd></div></dl>
    </div>
    <OrderOperationsPanel id={id} onChanged={async()=>{await query.refetch();}}/>
  </>;
}
