import { useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, MenuItem, Stack, TextField } from "@mui/material";
import { Link } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { PageHeader, DataTable } from "../../shared/components";
import { dateTime, money } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";
import { ChoiceField } from "../../shared/option-select";
import { FilterPanel } from "../../shared/filter-panel";

type Option = {id:string;name:string};
type MissingRow = {offer_id:string;product_id:string;product:string;variant_id:string;store:string;category:string;active:boolean};
type Missing = {items:MissingRow[];stores:Option[];categories:Option[];total:number;active_missing:number;required:boolean;policy_version:number;can_change_policy:boolean};
const message = (e:unknown) => e instanceof Error ? e.message : "عملیات انجام نشد.";
const fa = (n:number) => n.toLocaleString("fa-IR");

export function MissingProcurementReport(){
  const {authToken} = useWorkspace();
  const [draft,setDraft] = useState({store_id:"",category_id:"",active:""});
  const [filter,setFilter] = useState(draft);
  const [offset,setOffset] = useState(0);
  const [busy,setBusy] = useState(false);
  const [failure,setFailure] = useState("");
  const alertKey = useRef<{fingerprint:string;key:string}>();
  const limit=30;
  const path = "/backoffice/procurement/missing?"+new URLSearchParams({...filter,offset:String(offset),limit:String(limit)});
  const query = useQuery({queryKey:["missing-procurement",authToken,path],queryFn:()=>apiRequest<Missing>(path,authToken)});
  const data = query.data;
  async function toggle(){
    if(!data || busy) return;
    const input={version:data.policy_version,required:!data.required};
    const fingerprint=JSON.stringify(input);
    if(alertKey.current?.fingerprint!==fingerprint) alertKey.current={fingerprint,key:crypto.randomUUID()};
    setBusy(true);setFailure("");
    try {
      await apiRequest("/backoffice/procurement/policy",authToken,input,alertKey.current.key);
      alertKey.current=undefined;
      await query.refetch();
    } catch(e) {setFailure(message(e));}
    finally {setBusy(false);}
  }
  return <>
    <PageHeader title="پیشنهادهای فاقد قیمت خرید" description="قیمت خرید واقعی هر فروشگاه را از فرم قیمت‌گذاری همان پیشنهاد ثبت کنید. برای داده‌های قبلی مبلغی حدس زده نمی‌شود."/>
    {query.isPending && <p role="status">دریافت گزارش…</p>}
    {query.error && <Alert severity="error">{message(query.error)}</Alert>}
    {failure && <Alert severity="error">{failure}</Alert>}
    {!!data && <Stack spacing={2} mb={2}>
      <Alert severity={data.active_missing>0?"warning":"info"}>
        {fa(data.active_missing)} پیشنهاد فعال بدون قیمت خرید · کنترل ثبت سفارش {data.required?"فعال است":"غیرفعال است"}
      </Alert>
      {data.can_change_policy && <div>
        <Button type="button" variant="outlined" disabled={busy || (!data.required && data.active_missing>0)} onClick={()=>void toggle()}>
          {data.required?"غیرفعال‌کردن الزام برای سفارش جدید":"فعال‌کردن الزام برای سفارش جدید"}
        </Button>
        {!data.required && data.active_missing>0 && <p>پس از تکمیل پیشنهادهای فعال، امکان فعال‌کردن این کنترل فراهم می‌شود.</p>}
      </div>}
      <FilterPanel onSearch={()=>{setFilter({...draft});setOffset(0);}}>
        <div className="admin-filter-grid">
          <ChoiceField label="فروشگاه" options={data.stores} value={draft.store_id} clearLabel="همه" onChange={store_id=>setDraft({...draft,store_id})}/>
          <ChoiceField label="دسته و زیرمجموعه‌ها" options={data.categories} value={draft.category_id} clearLabel="همه" onChange={category_id=>setDraft({...draft,category_id})}/>
          <ChoiceField label="وضعیت پیشنهاد" options={[{id:"active",name:"فعال"},{id:"inactive",name:"غیرفعال"}]} value={draft.active} clearLabel="همه" onChange={active=>setDraft({...draft,active})}/>
        </div>
      </FilterPanel>
      <DataTable rows={data.items.map(row=>({...row,id:row.offer_id}))} searchable={false} columns={[
        {title:"محصول",render:r=><Link to={"/products/"+encodeURIComponent(r.product_id)}>{r.product}</Link>},
        {title:"فروشگاه",render:r=>r.store},{title:"دسته",render:r=>r.category||"—"},
        {title:"تنوع / پیشنهاد",render:r=><span dir="ltr">{r.variant_id} / {r.offer_id}</span>},
        {title:"وضعیت",render:r=>r.active?"فعال":"غیرفعال"},
      ]}/>
      {!data.items.length && <p>پیشنهاد فاقد قیمت خرید برای این فیلترها پیدا نشد.</p>}
    </Stack>}
    {(offset>0 || (data?.total??0)>limit) && <Stack direction="row" spacing={1}>
      <Button disabled={!offset||query.isFetching} onClick={()=>setOffset(Math.max(0,offset-limit))}>صفحه قبل</Button>
      <Button disabled={!data || offset+limit>=data.total || query.isFetching} onClick={()=>setOffset(offset+limit)}>صفحه بعد</Button>
    </Stack>}
  </>;
}

type Actual={id:string;quantity:number;unit_cost_rial:number;supplier_store_id:string;reason:string;document_reference?:string;replaces_id?:string;actor:string;at:string};
type Line={item_id:string;offer_id:string;variant_id:string;name:string;store_id:string;quantity:number;offer_version?:number;purchase_cost_rial:number|null;actual?:Actual[]};
type OrderCosts={lines:Line[];stores?:Option[];can_write:boolean};
type Entry={item_id:string;quantity:string;unit_cost_toman:string;supplier_store_id:string;reason:string;document_reference:string;replaces_id:string};

export function OrderProcurement({purchase}: {purchase:string}){
  const {authToken}=useWorkspace();
  const path="/backoffice/order-workspace/"+encodeURIComponent(purchase)+"/procurement";
  const query=useQuery({queryKey:["order-procurement",authToken,path],queryFn:()=>apiRequest<OrderCosts>(path,authToken)});
  const [entry,setEntry]=useState<Entry>();
  const [error,setError]=useState("");
  const [busy,setBusy]=useState(false);
  const request=useRef<{fingerprint:string;key:string}>();
  const data=query.data;
  const begin=(line:Line,actual?:Actual)=>{
    setError("");
    setEntry({item_id:line.item_id,quantity:actual?String(actual.quantity):"1",unit_cost_toman:actual?String(actual.unit_cost_rial/10):"",
      supplier_store_id:actual?.supplier_store_id??line.store_id,reason:"",document_reference:actual?.document_reference??"",replaces_id:actual?.id??""});
  };
  if(query.isPending) return <p role="status">دریافت قیمت خرید و سوابق تأمین…</p>;
  if(query.error) return <Alert severity="error">{message(query.error)}</Alert>;
  if(!data?.lines.length) return <Alert severity="info">قلم قابل ردیابی برای این سفارش پیدا نشد.</Alert>;
  return <Stack spacing={2}>
    {data.lines.map(line=>{
      const history=line.actual??[];
      const replaced=new Set(history.map(a=>a.replaces_id).filter(Boolean));
      const allocated=history.reduce((n,a)=>n+(replaced.has(a.id)?0:a.quantity),0);
      return <section className="panel" key={line.item_id}>
        <h3>{line.name||line.variant_id}</h3>
        <p>تعداد {fa(line.quantity)} · {data.stores?.find(s=>s.id===line.store_id)?.name ?? line.store_id}{line.offer_version?" · نسخهٔ پیشنهاد "+fa(line.offer_version):""}</p>
        <p>قیمت خرید هر واحد در زمان ثبت سفارش <strong>{line.purchase_cost_rial==null?"ثبت نشده":money(line.purchase_cost_rial)}</strong></p>
        {history.length>0&&<details>
          <summary>سابقهٔ بهای واقعی تأمین ({fa(history.length)})</summary>
          <ul>{[...history].reverse().map(a=><li key={a.id}>
            <strong>{money(a.unit_cost_rial)}</strong> برای {fa(a.quantity)} عدد · {data.stores?.find(s=>s.id===a.supplier_store_id)?.name??a.supplier_store_id}
            {" · "}{dateTime(a.at)} · ثبت‌کننده {a.actor} · {a.reason}{a.document_reference&&" · سند "+a.document_reference}
            {replaced.has(a.id)?" · اصلاح‌شده":data.can_write&&<Button disabled={busy} onClick={()=>begin(line,a)}>اصلاح ثبت</Button>}
          </li>)}</ul>
        </details>}
        {data.can_write && allocated<line.quantity && <Button disabled={busy} onClick={()=>begin(line)}>ثبت بهای واقعی تأمین</Button>}
        {entry?.item_id===line.item_id && <form onSubmit={async e=>{
          e.preventDefault();
          if(busy||!entry) return;
          const input={...entry,quantity:Number(entry.quantity)};
          const fingerprint=JSON.stringify(input);
          if(request.current?.fingerprint!==fingerprint)request.current={fingerprint,key:crypto.randomUUID()};
          setBusy(true);setError("");
          try {
            await apiRequest(path,authToken,input,request.current.key);
            request.current=undefined;
            setEntry(undefined);
            await query.refetch();
          } catch(e){setError(message(e));}finally{setBusy(false);}
        }}>
          {error&&<Alert severity="error">{error}</Alert>}
          <div className="commerce-grid">
            <TextField type="number" label="تعداد تأمین" value={entry.quantity} required disabled={busy} inputProps={{min:1,max:line.quantity,step:1}} onChange={e=>setEntry({...entry,quantity:e.target.value})}/>
            <TextField type="number" label="بهای واقعی هر واحد (تومان)" value={entry.unit_cost_toman} required disabled={busy} inputProps={{min:0.1,step:0.1}} onChange={e=>setEntry({...entry,unit_cost_toman:e.target.value})}/>
            <TextField select label="فروشگاه تأمین‌کنندهٔ واقعی" value={entry.supplier_store_id} required disabled={busy} onChange={e=>setEntry({...entry,supplier_store_id:e.target.value})}>
              {data.stores?.map(s=><MenuItem key={s.id} value={s.id}>{s.name}</MenuItem>)}
            </TextField>
            <TextField label="دلیل" value={entry.reason} required disabled={busy} inputProps={{maxLength:1000}} onChange={e=>setEntry({...entry,reason:e.target.value})}/>
            <TextField label="مرجع سند (اختیاری)" value={entry.document_reference} disabled={busy} inputProps={{maxLength:220}} onChange={e=>setEntry({...entry,document_reference:e.target.value})}/>
          </div>
          <Button type="submit" variant="contained" disabled={busy}>ثبت</Button><Button disabled={busy} onClick={()=>setEntry(undefined)}>انصراف</Button>
        </form>}
      </section>;
    })}
  </Stack>;
}
