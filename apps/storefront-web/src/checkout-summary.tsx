import { money, type Quote } from "../../../packages/commerce-client/types";
import { tomanInputMinor } from "./display-numbers";
import { OrderItems } from "./order-items";

const payable = (q: Quote) => q.funding_toman ?? q.total_toman;
const minorToToman = (amount: number) => {
  const fraction = amount % 10;
  return String((amount - fraction) / 10) + (fraction ? "." + fraction : "");
};

export function checkoutSavings(q: Quote) {
  if (q.sales_direct_discount_toman !== undefined) return q.sales_direct_discount_toman;
  const base = q.direct_discount_toman ?? "0";
  if (!Number(base) || !Number(q.markup_toman)) return base;
  // Compatibility with a running API that supplies the pricing snapshots but
  // not the aggregate yet. This projection never feeds an order or charge.
  let displayTotal = 0n;
  for (const line of q.lines) {
    if (!line.direct_discount_toman) continue;
    const saved = tomanInputMinor(line.direct_discount_toman);
    if (saved === null) return base;
    if (!line.markup?.bps || !line.reference_unit_price_toman) {
      displayTotal += BigInt(saved);
      continue;
    }
    const reference = tomanInputMinor(line.reference_unit_price_toman);
    const current = tomanInputMinor(line.unit_price_toman);
    if (reference === null || current === null) return base;
    const referenceMinor = BigInt(reference);
    const referenceMarkup = (referenceMinor * BigInt(line.markup.bps) + 5000n) / 10000n;
    displayTotal += (referenceMinor + referenceMarkup - BigInt(current)) * BigInt(line.quantity);
  }
  return displayTotal > 0n && displayTotal <= BigInt(Number.MAX_SAFE_INTEGER) ? minorToToman(Number(displayTotal)) : base;
}

// Ignore transient draft IDs and timestamps. Do not send an order if any of the
// visible terms changed between the selected payment preview and the quote.
export function checkoutReviewKey(q: Quote) {
  return JSON.stringify([
    q.address, q.payment_method?.id, q.sales_method?.id, q.sales_method?.name,
    q.subtotal_toman, q.total_toman, q.gateway_markup_toman, payable(q), checkoutSavings(q),
    q.coupon_code, q.discount_toman, q.wallet_selected_toman, q.shipping_toman, q.packaging_toman,
    q.lines.map(l=>[l.offer_id,l.quantity,l.unit_price_toman,l.total_toman]),
    q.shipments.map(s=>[s.store_id,s.method_id,s.method_name,s.collection_mode,s.fee_toman,s.packaging_fee_toman,
      s.delivery_from,s.delivery_to,s.delivery?.capacity_day,s.delivery?.slot?.window_id,
      s.delivery?.slot?.start_at,s.delivery?.slot?.end_at]),
  ]);
}

function saleBadge(method: Quote["sales_method"]) {
  const name = method?.name.replace(/ي/g,"ی") ?? "";
  const id = method?.id.toLowerCase() ?? "";
  if (/(?:^|[-_])(installments?|loan)(?:$|[-_])/.test(id) || /اقساط/.test(name)) {
    return {tone:"installment",text:"اقساطی"};
  }
  if (/(?:^|[-_])(credit|bnpl)(?:$|[-_])/.test(id) || /اعتبار/.test(name)) {
    return {tone:"credit",text:"اعتباری"};
  }
  return null;
}

function shipmentGroups(shipments: Quote["shipments"]) {
  const groups = new Map<string,{name:string; count:number; minor:number; collect:boolean}>();
  for (const shipment of shipments) {
    const collect = shipment.collection_mode === "collect";
    const key = JSON.stringify([shipment.method_name,collect]);
    const group = groups.get(key) ?? {name:shipment.method_name,count:0,minor:0,collect};
    group.count++;
    group.minor += collect ? 0 : (tomanInputMinor(shipment.fee_toman) ?? 0);
    groups.set(key,group);
  }
  return [...groups.entries()];
}

export function CheckoutSummary({quote}: {quote: Quote}) {
  const badge = saleBadge(quote.sales_method);
  const wallet = quote.wallet_selected_toman ?? "0";
  const discount = quote.discount_toman ?? "0";
  const direct = checkoutSavings(quote);
  const groups = shipmentGroups(quote.shipments);
  return (
    <div className="buy-order-summary">
      <section className="buy-summary-products" aria-labelledby="checkout-items-title">
        <div className="buy-summary-products-heading">
          <h3 id="checkout-items-title">اقلام سبد خرید</h3>
          {badge && <span className="buy-sale-badge" data-sale-tone={badge.tone}>{badge.text}</span>}
        </div>
        <OrderItems lines={quote.lines} />
      </section>
      <dl className="buy-summary-totals">
        <div className="buy-total">
          <dt>جمع کالاها</dt><dd>{money(quote.subtotal_toman)}</dd>
        </div>
        {Number(direct) > 0 && <div className="buy-total buy-direct-saving">
          <dt title="این تخفیف قبلاً در قیمت کالاها منظور شده است">سود شما از خرید</dt><dd>{money(direct)}</dd>
        </div>}
        {groups.map(([key,group]) => <div className="buy-total buy-summary-shipping-method" key={key}>
          <dt>{group.name}{group.count > 1 && <span> × {group.count.toLocaleString("fa-IR")}</span>}</dt>
          <dd>{group.collect ? "پرداخت هنگام تحویل" : money(minorToToman(group.minor))}</dd>
        </div>)}
        <div className="buy-total">
          <dt>جمع ارسال</dt><dd>{money(quote.shipping_toman)}</dd>
        </div>
        {Number(quote.packaging_toman) > 0 && <div className="buy-total">
          <dt>هزینه بسته‌بندی و عملیات</dt><dd>{money(quote.packaging_toman ?? "0")}</dd>
        </div>}
        {Number(discount) > 0 && <div className="buy-total">
          <dt>کد تخفیف {quote.coupon_code && <bdi>{quote.coupon_code}</bdi>}</dt>
          <dd>− {money(discount)}</dd>
        </div>}
        {Number(wallet) > 0 && <>
          <div className="buy-total"><dt>{quote.gateway_markup_toman ? "جمع سفارش پیش از هزینهٔ درگاه" : "جمع سفارش"}</dt><dd>{money(quote.total_toman)}</dd></div>
          <div className="buy-total"><dt>اعتبار کیف پول</dt><dd>− {money(wallet)}</dd></div>
        </>}
        {quote.gateway_markup_toman && <div className="buy-total">
          <dt>هزینهٔ پرداخت با این درگاه</dt><dd>{money(quote.gateway_markup_toman)}</dd>
        </div>}
        <div className="buy-total buy-grand">
          <dt>مبلغ قابل پرداخت</dt><dd>{money(payable(quote))}</dd>
        </div>
      </dl>
      {quote.coupon_scope_note && <p className="buy-note">{quote.coupon_scope_note}</p>}
    </div>
  );
}
