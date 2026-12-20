import { useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, MenuItem, Stack, TextField } from "@mui/material";
import { apiRequest } from "../../shared/api";
import { SectionHelp } from "../../shared/section-help";
import { dateTime, money } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";

type Option = {id:string;name:string};
const message = (e:unknown) => e instanceof Error ? e.message : "عملیات انجام نشد.";
const fa = (n:number) => n.toLocaleString("fa-IR");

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
  if(!data?.lines.length) return <section className="work-content-body"><h2>قیمت خرید و سابقهٔ تأمین</h2><p>قلم قابل ردیابی برای این سفارش پیدا نشد.</p></section>;
  return <Stack spacing={2} className="work-content-body">
    {data.lines.map(line=>{
      const history=line.actual??[];
      const replaced=new Set(history.map(a=>a.replaces_id).filter(Boolean));
      const allocated=history.reduce((n,a)=>n+(replaced.has(a.id)?0:a.quantity),0);
      return <section className="work-queue work-content-body compact-editor-stack" key={line.item_id}>
        <div className="work-row-actions">
          <h3>{line.name||line.variant_id}</h3>
          <SectionHelp section="order-procurement" label="راهنمای بهای واقعی تأمین"/>
        </div>
        <p>تعداد {fa(line.quantity)} · {data.stores?.find(s=>s.id===line.store_id)?.name ?? "فروشگاه سابق"}{line.offer_version?" · نسخهٔ پیشنهاد "+fa(line.offer_version):""}</p>
        <p>قیمت خرید هر واحد در زمان ثبت سفارش <strong>{line.purchase_cost_rial==null?"ثبت نشده":money(line.purchase_cost_rial)}</strong></p>
        {history.length>0&&<details>
          <summary>سابقهٔ بهای واقعی تأمین ({fa(history.length)})</summary>
          <ul>{[...history].reverse().map(a=><li key={a.id}>
            <strong>{money(a.unit_cost_rial)}</strong> برای {fa(a.quantity)} عدد · {data.stores?.find(s=>s.id===a.supplier_store_id)?.name??a.supplier_store_id}
            {" · "}{dateTime(a.at)} · ثبت‌کننده {a.actor} · {a.reason}{a.document_reference&&" · سند "+a.document_reference}
            {replaced.has(a.id)?" · اصلاح‌شده":data.can_write&&<Button disabled={busy} onClick={()=>begin(line,a)}>اصلاح ثبت</Button>}
          </li>)}</ul>
        </details>}
        {data.can_write && allocated<line.quantity && entry?.item_id!==line.item_id && <div>
          <Button variant="outlined" disabled={busy} onClick={()=>begin(line)}>ثبت بهای واقعی تأمین</Button>
        </div>}
        {entry?.item_id===line.item_id && <form className="compact-editor-stack" onSubmit={async e=>{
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
          <div className="compact-editor-grid">
            <TextField type="number" label="تعداد تأمین" value={entry.quantity} required disabled={busy} inputProps={{min:1,max:line.quantity,step:1}} onChange={e=>setEntry({...entry,quantity:e.target.value})}/>
            <TextField type="number" label="بهای واقعی هر واحد (تومان)" value={entry.unit_cost_toman} required disabled={busy} inputProps={{min:0.1,step:0.1}} onChange={e=>setEntry({...entry,unit_cost_toman:e.target.value})}/>
            <TextField select label="فروشگاه تأمین‌کنندهٔ واقعی" value={entry.supplier_store_id} required disabled={busy} onChange={e=>setEntry({...entry,supplier_store_id:e.target.value})}>
              {data.stores?.map(s=><MenuItem key={s.id} value={s.id}>{s.name}</MenuItem>)}
            </TextField>
            <TextField label="دلیل" value={entry.reason} required disabled={busy} inputProps={{maxLength:1000}} onChange={e=>setEntry({...entry,reason:e.target.value})}/>
            <TextField label="مرجع سند (اختیاری)" value={entry.document_reference} disabled={busy} inputProps={{maxLength:220}} onChange={e=>setEntry({...entry,document_reference:e.target.value})}/>
          </div>
          <div className="work-row-actions"><Button type="submit" variant="contained" disabled={busy}>ثبت بهای تأمین</Button><Button disabled={busy} onClick={()=>setEntry(undefined)}>انصراف</Button></div>
        </form>}
      </section>;
    })}
  </Stack>;
}
