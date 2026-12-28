import { useId } from "react";
import type { Purchase } from "../../../packages/commerce-client/types";
import { persianDigits } from "../../../packages/date-controls/calendar";

function failureDetails(raw: string | undefined) {
  const text = raw?.trim() ?? "";
  const parts = text.match(/\s*\(((?:کد|وضعیت|HTTP)\s+[-\d۰-۹٠-٩]+)\)\.?$/);
  let reason = (parts ? text.slice(0, parts.index) : text).replace(/^(?:زیبال|دیجی‌پی)\s*:\s*/, "").trim();
  if (/^طبق اعلام زیبال، پرداخت انجام نشده یا ناموفق بوده است\.?$/.test(reason)) {
    reason = "زیبال علت دقیق ناموفق‌بودن پرداخت را اعلام نکرد.";
  }
  return { reason, code: parts?.[1] };
}

type Feedback = {
  title: string;
  description: string;
  tone: "success" | "failure" | "warning" | "info";
  next?: "check" | "support" | "wallet" | "review";
};

export function GatewayOrderFeedback({ order, outcome, now, busy, onRefresh }: {
  order: Purchase;
  outcome: string | null;
  now: number;
  busy: boolean;
  onRefresh: () => void;
}) {
  if (!order.gateway_payment) return null;
  const status = order.payment_status;
  const reserveEnded = Date.parse(order.quote.reserved_until) <= now;
  const canRetry = order.status === "awaiting-confirmation" && !reserveEnded && !order.gateway_retired;
  const supportLink = "/account/support?order=" + encodeURIComponent(order.number);
  const reviewLink = "/checkout?purchase=" + encodeURIComponent(order.id);
  const retryOrReview = canRetry ? undefined : order.status === "cancelled" ? undefined : "review";
  const { reason, code } = failureDetails(order.gateway_error_message);
  let feedback: Feedback;
  let showReason = false;

  if (status === "paid") {
    if (!outcome) return null;
    feedback = { tone: "success", title: "پرداخت موفق بود", description: "پرداخت تأیید شد و سفارش برای پردازش ثبت شده است." };
  } else if (status === "paid-credit") {
    feedback = { tone: "info", title: "وجه به کیف پول منتقل شد", description: "مبلغ تأیید شد، اما سفارش با این پرداخت تکمیل نشد. موجودی کیف پول و وضعیت سفارش را بررسی کنید.", next: "wallet" };
  } else if (status === "paid-external-review") {
    feedback = { tone: "warning", title: "پرداخت تأیید شد، سفارش نیاز به بررسی دارد", description: "برای این سفارش دوباره پرداخت نکنید. وضعیت را با پشتیبانی پیگیری کنید.", next: "support" };
  } else if (order.status === "cancelled") {
    return null;
  } else if (order.gateway_retired) {
    const needsReview = !!order.gateway_attempt_id && status !== "failed";
    feedback = {
      tone: "info", title: "درگاه این سفارش دیگر در دسترس نیست",
      description: needsReview ? "نتیجهٔ تلاش قبلی را با پشتیبانی پیگیری کنید." : "برای ادامهٔ خرید، درگاه دیگری انتخاب کنید.",
      next: needsReview ? "support" : "review",
    };
  } else if (status === "failed" || (outcome === "failed" && !order.gateway_can_check && status !== "gateway-error")) {
    showReason = true;
    feedback = {
      tone: "failure", title: "پرداخت ناموفق بود",
      description: canRetry ? "سفارش ثبت شده و هنوز در انتظار پرداخت است. برای تلاش دوباره نیازی به ثبت سفارش جدید نیست."
        : "پرداخت سفارش تأیید نشد. برای ادامه، قیمت و شرایط سفارش را دوباره بررسی کنید.",
      next: retryOrReview,
    };
  } else if (outcome === "cancelled") {
    feedback = {
      tone: "info", title: "پرداخت را کامل نکردید",
      description: "از صفحهٔ درگاه برگشتید و پرداختی برای این سفارش تأیید نشده است.",
      next: retryOrReview,
    };
  } else if (outcome === "callback-origin") {
    feedback = {
      tone: "failure", title: "درگاه پرداخت باز نشد",
      description: "از این آدرس نمی‌توان به درگاه متصل شد. سفارش هنوز در انتظار پرداخت است. آدرس فروشگاه را بررسی کنید یا با پشتیبانی تماس بگیرید.",
      next: "support",
    };
  } else if (order.gateway_can_check) {
    showReason = true;
    feedback = {
      tone: "warning", title: "نتیجهٔ پرداخت هنوز قطعی نیست",
      description: "اگر مبلغی از حسابتان کسر شده، دوباره پرداخت نکنید. ابتدا وضعیت همین سفارش را تازه‌سازی کنید یا از پشتیبانی کمک بگیرید.",
      next: "check",
    };
  } else if ((status === "gateway-error" || outcome === "start-error") && canRetry) {
    showReason = true;
    feedback = { tone: "failure", title: "درگاه پرداخت باز نشد", description: "سفارش ثبت شده است. می‌توانید دوباره پرداخت همین سفارش را شروع کنید." };
  } else if (order.status === "requires-reconfirmation" || reserveEnded) {
    feedback = {
      tone: "info", title: "مهلت پرداخت این سفارش تمام شده است",
      description: "پیش از پرداخت، قیمت و شرایط ارسال سفارش را دوباره بررسی کنید.",
      next: "review",
    };
  } else if (canRetry) {
    feedback = {
      tone: "info", title: "سفارش در انتظار پرداخت است",
      description: "پرداخت تأیید نشده است. در صورت باز بودن رزرو، می‌توانید پرداخت همین سفارش را ادامه دهید.",
    };
  } else {
    return null;
  }

  return <section className="buy-payment-result" data-tone={feedback.tone} aria-label="نتیجهٔ پرداخت">
    <div className="buy-payment-result-main">
      <span className="buy-payment-result-icon" aria-hidden="true">{feedback.tone === "success" ? "✓" : feedback.tone === "info" ? "…": "!"}</span>
      <div role={feedback.tone === "failure" || feedback.tone === "warning" ? "alert" : "status"}>
        <h3>{feedback.title}</h3>
        <p>{feedback.description}</p>
        {showReason && reason && <p className="buy-payment-result-reason"><strong>پیام درگاه</strong> {reason}</p>}
      </div>
    </div>
    {(feedback.next || (showReason && code)) && <div className="buy-payment-result-bottom">
      <div className="buy-payment-result-actions">

        {feedback.next === "review" && <a className="buy-secondary" href={reviewLink}>بررسی دوبارهٔ سفارش</a>}
        {feedback.next === "check" && <button className="buy-secondary" type="button" disabled={busy} onClick={onRefresh}>بررسی وضعیت پرداخت</button>}
        {feedback.next === "wallet" && <a className="buy-secondary" href="/wallet">مشاهدهٔ کیف پول</a>}
        {["check", "support"].includes(feedback.next ?? "") && <a className="buy-link" href={supportLink}>پیگیری از پشتیبانی</a>}
      </div>
      {showReason && code && <details className="buy-payment-result-code">
        <summary>جزئیات فنی درگاه</summary>
        <span>{order.quote.payment_method.name} · <bdi>{code}</bdi></span>
      </details>}
    </div>}
  </section>;
}

export type OrderReceipt = {
  order_number: string;
  status: string;
  tracking_number?: string;
  internal_reference?: boolean;
  gateway_message?: string;
  verification_pending?: boolean;
};

function orderReceiptFeedback(receipt: OrderReceipt): Feedback {
  switch (receipt.status) {
    case "paid":
      return { tone: "success", title: "پرداخت شما با موفقیت انجام شد", description: "سفارش برای پردازش ثبت شد." };
    case "paid-credit":
      return { tone: "info", title: "پرداخت تأیید شد و مبلغ به کیف پول برگشت", description: "وضعیت سفارش را از لینک پایین بررسی کنید." };
    case "paid-external-review":
      return { tone: "warning", title: "پرداخت تأیید شد و سفارش نیاز به بررسی دارد", description: "وضعیت سفارش را پیگیری کنید و دوباره پرداخت نکنید." };
    case "failed":
    case "cancelled":
      return { tone: "failure", title: "پرداخت موفق نبود", description: "برای پیگیری، جزئیات سفارش را ببینید." };
    case "gateway-error":
      if (!receipt.verification_pending) {
        return { tone: "failure", title: "پرداخت موفق نبود", description: "درگاه نتوانست این پرداخت را انجام دهد." };
      }
  }
  return { tone: "warning", title: "نتیجهٔ پرداخت هنوز قطعی نیست", description: "اگر مبلغ از حساب شما کسر شده، پیش از پرداخت مجدد وضعیت سفارش را بررسی کنید." };
}

export function OrderPaymentReceipt({ receipt, example = false }: { receipt: OrderReceipt; example?: boolean }) {
  const feedback = orderReceiptFeedback(receipt);
  const heading = useId();
  return <section className="buy-payment-result buy-order-payment-summary" data-tone={feedback.tone} aria-labelledby={heading}>
    <div className="buy-payment-result-main">
      <span className="buy-payment-result-icon" aria-hidden="true">{feedback.tone === "success" ? "✓" : feedback.tone === "info" ? "…" : "!"}</span>
      <div role={feedback.tone === "failure" ? "alert" : "status"}>
        <h2 id={heading}>{feedback.title}</h2>
        <p>{feedback.description}</p>
        {receipt.gateway_message && <p className="buy-payment-result-reason"><strong>پیام درگاه</strong> {receipt.gateway_message}</p>}
      </div>
    </div>
    <dl className="buy-order-payment-identifiers">
      <div><dt>شماره سفارش</dt><dd><bdi>{persianDigits(receipt.order_number)}</bdi></dd></div>
      <div><dt>{receipt.internal_reference ? "شناسه پیگیری چریوا" : "شماره پیگیری پرداخت"}</dt><dd>{receipt.tracking_number ? <bdi dir="ltr">{persianDigits(receipt.tracking_number)}</bdi> : "ثبت نشده"}</dd></div>
    </dl>
    {!example && <a className="buy-link" href={"/account/orders/" + encodeURIComponent(receipt.order_number)}>مشاهده جزئیات سفارش</a>}
  </section>;
}
