import { label, money as formatMoney, type PaymentRefund, type Purchase } from "../../../packages/commerce-client/types";
import { checkoutSavings } from "./checkout-summary";
import { purchaseProgress } from "../../../packages/commerce-client/order-progress";
import { OrderProgress } from "../../../packages/commerce-client/order-progress-view";
import "../../../packages/commerce-client/order-requests.css";
const money=(value:string)=>formatMoney(value).replace(/\d/g,d=>"۰۱۲۳۴۵۶۷۸۹"[Number(d)]);

export function CustomerPurchaseProgress({purchase:p}:{purchase:Purchase}) {
 return <section className="order-requests-panel" aria-label="روند سفارش"><h3>روند سفارش</h3>
  <OrderProgress steps={purchaseProgress(p.order_status,p.created_at,p.events??[])} label="مراحل سفارش"/>
  {p.order_status==="cancelled"&&<p className="order-progress-exception" role="status">سفارش لغو شده است؛ وضعیت استرداد را در درخواست‌ها و بخش مالی ببینید.</p>}
  <p>وضعیت پرداخت: <strong>{label(p.payment_status)}</strong></p>
 </section>;
}
function CustomerPaymentRefunds({ refunds }: { refunds: PaymentRefund[] }) {
 if(!refunds.length)return null;
 const labels={pending:"در انتظار نتیجهٔ درگاه",completed:"انجام‌شده",failed:"ناموفق"};
 return <details><summary>استردادهای سفارش ({refunds.length.toLocaleString("fa-IR")})</summary>
  <ul className="customer-payment-history">{refunds.map(refund=><li key={refund.id}>
   <strong>{labels[refund.status]}{refund.provider && " · " + refund.provider}</strong>
   {Number(refund.online_toman)>0&&<span>استرداد آنلاین {money(refund.online_toman)}</span>}
   {Number(refund.wallet_toman)>0&&<span>سهم کیف پول {money(refund.wallet_toman)}</span>}
   {refund.provider_reference&&<span>مرجع <bdi>{refund.provider_reference}</bdi></span>}
   <time dateTime={refund.at}>{new Date(refund.at).toLocaleString("fa-IR",{timeZone:"Asia/Tehran"})}</time>
  </li>)}</ul>
 </details>;
}

export function CustomerOrderFinance({purchase:p}:{purchase:Purchase}) {
 const online=p.quote.payment_method.kind==="online-gateway";
 const saving=checkoutSavings(p.quote);
 const walletUsed=online?(p.confirmed_at?p.quote.wallet_selected_toman??"0":"0"):p.wallet_consumed_toman??"0";
 return <section className="order-requests-panel customer-order-finance" aria-label="پرداخت‌ها و تخفیف سفارش"><h3>پرداخت‌ها و تخفیف سفارش</h3>
 <dl>
  <div><dt>جمع کالاها</dt><dd>{money(p.quote.subtotal_toman)}</dd></div>
  {Number(saving)>0&&<div><dt title="این تخفیف قبلاً در قیمت کالاها منظور شده است">سود شما از خرید</dt><dd>{money(saving)}</dd></div>}
  <div><dt>هزینه ارسال</dt><dd>{money(p.quote.shipping_toman)}</dd></div>
  {Number(p.quote.packaging_toman) > 0 && <div><dt>هزینه بسته‌بندی و عملیات</dt><dd>{money(p.quote.packaging_toman ?? "0")}</dd></div>}
  <div><dt>کد تخفیف {p.quote.coupon_code&&<bdi>{p.quote.coupon_code}</bdi>}</dt><dd>{money(p.quote.discount_toman??"0")}</dd></div>
  {p.quote.gateway_markup_toman&&<div><dt>هزینهٔ پرداخت با درگاه</dt><dd>{money(p.quote.gateway_markup_toman)}</dd></div>}
  <div><dt>مبلغ قابل پرداخت سفارش</dt><dd>{money(p.quote.total_with_gateway_toman??p.quote.total_toman)}</dd></div>
  {online&&<div><dt>{p.confirmed_at?"پرداخت اینترنتی":"مبلغ درگاه"}</dt><dd>{money(p.quote.funding_toman??"0")}</dd></div>}
  {(!online||Number(walletUsed)>0)&&<div><dt>پرداخت از کیف پول</dt><dd>{money(walletUsed)}</dd></div>}
 </dl>
 {p.quote.coupon_scope_note&&<p className="buy-note">{p.quote.coupon_scope_note}</p>}
 {!p.confirmed_at&&<p>تا پیش از قطعی‌شدن پرداخت، اعتبار انتخاب‌شده مصرف قطعی محسوب نمی‌شود.</p>}
 {p.payment_status==="returned-to-wallet"&&<p>وجه سفارش به کیف پول بازگردانده شده است؛ جزئیات رسیدگی را در درخواست‌ها ببینید.</p>}
 {!!p.payment_attempts?.length && <details>
 <summary>سابقه پرداخت ({p.payment_attempts.length.toLocaleString("fa-IR")})</summary>
 <ul className="customer-payment-history">{p.payment_attempts.map(attempt=><li key={attempt.id}>
  <strong>{attempt.purpose==="gateway-payment"?"تلاش پرداخت اینترنتی":attempt.purpose==="order-payment"?"پرداخت سفارش از کیف پول":"واریز برای تأمین اعتبار"}</strong>
  <span>{attempt.method_name} · {money(attempt.amount_toman)} · {label(attempt.status)}</span>
  <time dateTime={attempt.updated_at}>{new Date(attempt.updated_at).toLocaleString("fa-IR",{timeZone:"Asia/Tehran"})}</time>
 </li>)}</ul></details>}
 {p.confirmed_at&&<CustomerPaymentRefunds refunds={p.payment_refunds??[]}/>}
 </section>;
}
