import { useCallback } from "react";
import "../../../../../packages/commerce-client/order-requests.css";
import { OrderRequestsPanel } from "../../../../../packages/commerce-client/order-requests-panel";
import { OrderHistoryPanel } from "../../../../../packages/commerce-client/order-history-panel";
import { useWorkspace } from "../../shared/workspace";
import { apiRequest } from "../../shared/api";

export function PurchaseRequests({id,onChanged}:{id:string;onChanged?:()=>void|Promise<void>}) {
 const {authToken,surface}=useWorkspace();
 const request=useCallback(<T,>(path:string,body?:unknown,key?:string)=>apiRequest<T>(path,authToken,body,key),[authToken]);
 return <>
  {surface === "seller" && <details className="panel">
    <summary>راهنمای رسیدگی به مرجوعی</summary>
    <ol>
      <li>در پرونده، قلم مربوط به فروشگاه و مسئول دریافت را بررسی کنید.</li>
      <li>اگر کالا به فروشگاه ارجاع شده، فقط تعداد واقعاً رسیده را ثبت کنید. بعد نتیجهٔ بازرسی همان تعداد را وارد کنید.</li>
      <li>برای کالای پذیرفته‌شده، کد رهگیری جایگزین یا تاریخ و مرجع پرداختی را که واقعاً انجام داده‌اید ثبت کنید.</li>
      <li>اگر چریوا گیرنده بوده، پس از دریافت بسته از چریوا، تحویل کالا به فروشگاه را تأیید کنید.</li>
    </ol>
  </details>}
  <OrderRequestsPanel id={id} prefix={`/${surface}/purchases`} request={request} onChanged={onChanged}/>
 </>;
}

export function PurchaseHistory({id,version}:{id:string;version:number}) {
 const {authToken,surface}=useWorkspace();
 const request=useCallback(<T,>(path:string)=>apiRequest<T>(path,authToken),[authToken]);
 return <OrderHistoryPanel path={`/${surface}/purchases/${encodeURIComponent(id)}/history`} version={version} request={request} initiallyOpen={surface === "backoffice"}/>;
}
