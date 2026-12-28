import { useState, type FormEvent } from "react";
import { PersianDateField } from "../date-controls/persian-date-field";
import { money, type OrderRequest, type RequestItem, type ReturnRequestItem } from "./types";

const actionLabels: Record<string, string> = {
  assign: "تعیین مسئول و هزینهٔ ارسال",
  receive: "ثبت دریافت فیزیکی",
  inspect: "ثبت نتیجهٔ بازرسی",
  forward: "ثبت ارسال کالا از چریوا به فروشنده",
  "forward-receive": "تأیید دریافت کالا توسط فروشنده",
  refund: "ثبت بازپرداخت",
  replace: "ساخت سفارش جایگزین",
  "seller-refund": "ثبت بازپرداخت انجام‌شده توسط فروشنده",
  "seller-replace": "ثبت ارسال جایگزین توسط فروشنده",
};
const conditions: Record<string, string> = {
  sellable: "پذیرفته شد، سالم", defective: "پذیرفته شد، معیوب", rejected: "رد شد",
};
const refundStatuses: Record<string, string> = {
  "bank-pending": "انتقال دستی در انتظار", "bank-completed": "وجه برگشت داده شد", "wallet-returned": "به کیف پول برگشت", "online-completed": "استرداد آنلاین تأیید شد",
};
const payers: Record<string, string> = { cherriva: "چریوا", seller: "فروشنده", customer: "مشتری" };

export function ReturnItemPanel({ row, item, details, prefix, busy, submit }: {
  row: OrderRequest; item: RequestItem; details: ReturnRequestItem; prefix: string; busy: boolean;
  submit: (path: string, body: unknown) => void;
}) {
  const [action, setAction] = useState(details.allowed_actions[0] ?? "");
  const [quantity, setQuantity] = useState(1);
  const [reason, setReason] = useState("");
  const [destination, setDestination] = useState(details.destination ?? "cherriva");
  const [returnPayer, setReturnPayer] = useState(details.return_shipping_payer ?? "");
  const [shippingPayer, setShippingPayer] = useState(details.replacement_shipping_payer ?? "");
  const [condition, setCondition] = useState("defective");
  const [reference, setReference] = useState(details.return_tracking ?? "");
  const [method, setMethod] = useState("bank");
  const [instructions, setInstructions] = useState("");
  const [paidDate, setPaidDate] = useState("");
  const [offer, setOffer] = useState(details.offers?.[0]?.id ?? "");
  const [shipping, setShipping] = useState("");
  const [cost, setCost] = useState("");
  const preview = details.refund_previews?.find(p => p.quantity === quantity);
  const assigning = action === "assign";
  const bank = action === "refund" && method === "bank";
  const manualSeller = action === "seller-refund";
  const paying = action === "refund" || manualSeller;
  const needsReference = manualSeller || action === "forward" || action === "seller-replace";
  const seller = prefix.startsWith("/seller/");
  const customer = prefix.startsWith("/storefront/");
  const replacementLink = (n: string) => customer ? "/account/orders/" + encodeURIComponent(n) : "/orders/" + encodeURIComponent(n);
  const ordinaryReady = details.units.filter(u => u.received && ["sellable","defective"].includes(u.condition ?? "") &&
    !u.refund_status && !u.replacement_number && !u.replacement_status && !u.dispatch_reference).length;
  const limit = (() => {
    switch (action) {
      case "receive": return details.units.filter(u=>!u.received).length;
      case "inspect": return details.units.filter(u=>u.received&&!u.condition).length;
      case "forward": return details.units.filter(u=>["sellable","defective"].includes(u.condition ?? "")&&!u.forward_tracking).length;
      case "forward-receive": return details.units.filter(u=>u.forward_tracking&&!u.forward_received).length;
      case "replace": return Math.min(ordinaryReady,details.offers?.find(x=>x.id===offer)?.stock??0);
      default: return ordinaryReady;
    }
  })();
  const valid = assigning || (quantity >= 1 && quantity <= limit && (!paying ||
    Boolean(preview && (!(bank || manualSeller) || preview.can_bank))));

  function save(event: FormEvent) {
    event.preventDefault();
    if (!valid) return;
    const base = { version: row.version, order_id: item.order_id, item_id: item.item_id, quantity, reason };
    const scope = seller ? "/seller" : "/backoffice";
    const path = scope + "/order-requests/" + encodeURIComponent(row.id);
    if (action === "refund" && preview) {
      submit(path + "/refund", { ...base, method, instructions, accepted_amount_toman: preview.amount_toman });
      return;
    }
    const input = {
      ...base, action,
      ...(assigning ? { destination, return_shipping_payer: returnPayer, replacement_shipping_payer: shippingPayer, reference } : {}),
      ...(action==="inspect" ? { condition } : {}),
      ...(needsReference ? { reference } : {}),
      ...(manualSeller ? { paid_date: paidDate, amount_toman: preview?.amount_toman } : {}),
      ...(action==="replace" ? { offer_id: offer, shipping_method: shipping, supply_cost_toman: cost } : {}),
    };
    submit(path + "/return-items", input);
  }

  return <section className="return-line">
    <strong>{item.name} · {item.store_name} · {item.quantity.toLocaleString("fa-IR")} عدد</strong>
    {item.reason && <p>{item.reason}</p>}
    <p>{details.destination ? "دریافت توسط " + payers[details.destination] : "مسئول دریافت هنوز تعیین نشده است."}
      {details.return_tracking && <> · رهگیری برگشت <bdi>{details.return_tracking}</bdi></>}
    </p>
    {details.return_shipping_payer && <p>هزینهٔ برگشت با {payers[details.return_shipping_payer]} · هزینهٔ ارسال جایگزین با {payers[details.replacement_shipping_payer ?? ""]}</p>}
    {!!details.units.length && <ul className="return-unit-list">{details.units.map(unit=><li key={unit.number}>
      <span>واحد {unit.number.toLocaleString("fa-IR")} · {unit.condition ? conditions[unit.condition] : unit.received ? "دریافت شده، در انتظار بازرسی" : "در انتظار دریافت"}</span>
      {unit.refund_status && <span>{refundStatuses[unit.refund_status] ?? unit.refund_status}</span>}
      {unit.replacement_number && (seller ? <span>جایگزین {unit.replacement_number}</span> : <a className="buy-link" href={replacementLink(unit.replacement_number)}>مشاهدهٔ سفارش جایگزین {unit.replacement_number}</a>)}
      {unit.replacement_status && !unit.dispatch_reference && <span>جایگزین ثبت شد</span>}
      {unit.dispatch_reference && <span>رهگیری جایگزین <bdi>{unit.dispatch_reference}</bdi></span>}
      {unit.forward_tracking && <span>{unit.forward_received ? "فروشنده کالا را دریافت کرد" : "ارسال به فروشنده"} · <bdi>{unit.forward_tracking}</bdi></span>}
    </li>)}</ul>}
    {!!details.allowed_actions.length && <details>
      <summary>عملیات این قلم</summary>
      <form onSubmit={save}><fieldset disabled={busy}>
        <label>اقدام<select value={action} onChange={e=>{setAction(e.target.value);setQuantity(1);setReference(e.target.value==="assign" ? details.return_tracking??"" : "");}}>
          {details.allowed_actions.map(key=><option key={key} value={key}>{actionLabels[key]}</option>)}
        </select></label>
        {!assigning && !!limit && <label>تعداد<input required type="number" min={1} max={limit} value={quantity || ""} onChange={e=>setQuantity(Number(e.target.value))}/></label>}
        {!assigning && !limit && <p>برای این اقدام واحد واجد شرایط وجود ندارد.</p>}
        {assigning && <>
          <label>مسئول دریافت<select value={destination} onChange={e=>setDestination(e.target.value as "cherriva" | "seller")}><option value="cherriva">چریوا</option><option value="seller">فروشنده</option></select></label>
          <label>مسئول هزینهٔ برگشت<select required value={returnPayer} onChange={e=>setReturnPayer(e.target.value)}><option value="">انتخاب کنید</option>{Object.entries(payers).map(([id,name])=><option key={id} value={id}>{name}</option>)}</select></label>
          <label>مسئول هزینهٔ ارسال جایگزین<select required value={shippingPayer} onChange={e=>setShippingPayer(e.target.value)}><option value="">انتخاب کنید</option>{Object.entries(payers).map(([id,name])=><option key={id} value={id}>{name}</option>)}</select></label>
        </>}
        {action==="inspect" && <label>نتیجهٔ بازرسی<select value={condition} onChange={e=>setCondition(e.target.value)}>{Object.entries(conditions).map(([id,name])=><option key={id} value={id}>{name}</option>)}</select></label>}
        {(assigning || needsReference) && <label>{manualSeller ? "شماره پیگیری انتقال بانکی" : "کد رهگیری"}<input required={needsReference} maxLength={150} value={reference} onChange={e=>setReference(e.target.value)}/></label>}
        {action==="refund" && <label>روش<select value={method} onChange={e=>setMethod(e.target.value)}><option value="bank">انتقال بانکی دستی</option><option value="wallet">بازگشت با حفظ محدودیت منابع به کیف پول</option></select></label>}
        {bank && <label>مقصد بانکی تأییدشدهٔ مشتری<textarea required maxLength={1000} value={instructions} onChange={e=>setInstructions(e.target.value)}/></label>}
        {manualSeller && <PersianDateField label="تاریخ واقعی انتقال" required value={paidDate} onChange={setPaidDate} disabled={busy} />}
        {paying && preview && <p>مبلغ این تعداد {money(preview.amount_toman)}{(bank || manualSeller) && !preview.can_bank && " · انتقال بانکی برای این مبلغ مجاز نیست."}</p>}
        {paying && !preview && <p>این انتخاب مبلغ قابل استرداد ندارد یا نیازمند بررسی مالی است.</p>}
        {action==="replace" && <>
          <label>عرضهٔ جایگزین برای همین تنوع<select required value={offer} onChange={e=>setOffer(e.target.value)}>{details.offers?.map(item=><option key={item.id} value={item.id}>{item.store} · {item.stock.toLocaleString("fa-IR")} موجود</option>)}</select></label>
          <label>روش ارسال جایگزین<input maxLength={120} value={shipping} onChange={e=>setShipping(e.target.value)}/></label>
          <label>بهای تأمین کل جایگزین به تومان<input inputMode="numeric" value={cost} onChange={e=>setCost(e.target.value)} /></label>
          <p>برای فروشندهٔ جایگزین، روش ارسال و بهای تأمین را وارد کنید. مبلغ قابل پرداخت مشتری صفر است.</p>
        </>}
        <label>شرح اقدام<textarea required maxLength={1000} value={reason} onChange={e=>setReason(e.target.value)}/></label>
        <button type="submit" disabled={!valid}>{actionLabels[action]}</button>
      </fieldset></form>
    </details>}
  </section>;
}
