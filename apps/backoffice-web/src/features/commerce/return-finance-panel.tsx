import { useState } from "react";
import { Alert, Button, Stack, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { DataTable } from "../../shared/components";
import { apiRequest } from "../../shared/api";
import { money } from "../../../../../packages/commerce-client/types";

type Adjustment = {
  id: string; purchase_number: string; request_number: string; store_id: string; store_name: string;
  item: string; quantity: number; kind: string; status: string; settlement_status: string;
  customer_refund_toman?: string; platform_discount_toman?: string; seller_discount_toman?: string;
  commission_base_toman?: string; supply_cost_toman?: string; shipping_payer?: string;
  reference?: string; replacement_number?: string; at: string;
};
const kinds: Record<string,string> = { bank:"بازپرداخت بانکی چریوا", wallet:"بازگشت به کیف پول", "seller-bank":"پرداخت مستقیم فروشنده", replacement:"سفارش جایگزین", "seller-replacement":"ارسال جایگزین توسط فروشنده" };
const statuses: Record<string,string> = { "bank-pending":"در انتظار انتقال", "bank-completed":"انتقال ثبت شد", "wallet-returned":"بازگشت به کیف پول", cancelled:"لغو شده", shipped:"ارسال شده", delivered:"تحویل‌شده" };
const payers: Record<string,string> = { cherriva:"چریوا", seller:"فروشنده", customer:"مشتری" };

export function ReturnFinancePanel({ token }: { token: string }) {
  const [input,setInput] = useState("");
  const [order,setOrder] = useState("");
  const [offset,setOffset] = useState(0);
  const query = useQuery({ queryKey:["return-finance",token,order,offset], queryFn:()=>apiRequest<{items:Adjustment[]; total:number}>(
    "/backoffice/commerce/return-finance?" + new URLSearchParams({order,offset:String(offset)}), token),
  });
  return <section className="panel commerce-list">
    <h2>تعدیلات مرجوعی اقلام</h2>
    <p>بازپرداخت مشتری، سهم تخفیف و بهای تأمین جایگزین برای رسیدگی به تسویه از هم جدا ثبت می‌شوند.</p>
    <form onSubmit={event=>{event.preventDefault();setOrder(input.trim());setOffset(0);}}>
      <Stack direction={{xs:"column",sm:"row"}} gap={1} mb={2}>
        <TextField size="small" label="شماره سفارش اصلی" value={input} onChange={event=>setInput(event.target.value)} />
        <Button type="submit">جست‌وجو</Button>
        <Button onClick={()=>void query.refetch()}>به‌روزرسانی</Button>
      </Stack>
    </form>
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    {query.isPending && <p role="status">دریافت تعدیلات…</p>}
    {query.data && <DataTable rows={query.data.items} columns={[
      { title:"سفارش و پرونده", render:(row)=><><Link to={"/orders/"+encodeURIComponent(row.purchase_number)}>{row.purchase_number}</Link><small>پرونده {row.request_number}</small></> },
      { title:"فروشگاه و قلم", render:(row)=><>{row.store_name||row.store_id}<small>{row.item} · {row.quantity.toLocaleString("fa-IR")} عدد</small></> },
      { title:"نوع و وضعیت", render:(row)=><>{kinds[row.kind]}<small>{statuses[row.status]??"در فرایند تأمین و ارسال"}</small></> },
      { title:"وجه و مرجع", render:(row)=><>{row.customer_refund_toman&&money(row.customer_refund_toman)}{row.reference&&<small><bdi>{row.reference}</bdi></small>}{row.replacement_number&&<Link to={"/orders/"+encodeURIComponent(row.replacement_number)}>جایگزین {row.replacement_number}</Link>}</> },
      { title:"مبنای تعدیل", render:(row)=><>{row.commission_base_toman&&<small>پایهٔ کمیسیون {money(row.commission_base_toman)}</small>}{row.platform_discount_toman&&<small>تخفیف چریوا {money(row.platform_discount_toman)}</small>}{row.seller_discount_toman&&<small>تخفیف فروشنده {money(row.seller_discount_toman)}</small>}{row.supply_cost_toman&&<small>بهای تأمین {money(row.supply_cost_toman)}</small>}{row.shipping_payer&&<small>مسئول حمل {payers[row.shipping_payer]}</small>}</> },
      { title:"رسیدگی مالی", render:(row)=><>{row.settlement_status==="cancelled"?"لغو شده":"در انتظار بررسی تسویه"}<small>{new Date(row.at).toLocaleDateString("fa-IR")}</small></> },
    ]} />}
    {query.data && query.data.total > 50 && <Stack direction="row" gap={1}><Button disabled={offset===0} onClick={()=>setOffset(offset-50)}>صفحهٔ قبل</Button><Button disabled={offset+50>=query.data.total} onClick={()=>setOffset(offset+50)}>صفحهٔ بعد</Button></Stack>}
  </section>;
}
