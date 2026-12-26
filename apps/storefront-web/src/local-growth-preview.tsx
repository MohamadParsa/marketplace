import { useEffect, useState } from "react";
import { LoadingPlaceholder } from "./busy-region";
import { OrderPaymentReceipt } from "./checkout-payment-feedback";
import "./local-growth-preview.css";

export function isLocalGrowthPreviewEnabled() {
  return import.meta.env.VITE_CHERRIVA_LOCAL_PREVIEW === "true" &&
    ["localhost", "127.0.0.1"].includes(location.hostname);
}

export function localGrowthPreview() {
  return isLocalGrowthPreviewEnabled() ? new URLSearchParams(location.search).get("preview") ?? "" : "";
}

const variants = [
  ["logo", "حرکت نشان"],
  ["loader", "لودر چریوا"],
  ["progress", "نوار پیشرفت"],
  ["paid", "پرداخت موفق"],
  ["pending", "پرداخت در حال بررسی"],
  ["failed", "پرداخت ناموفق"],
] as const;

export function BrandMotionPreview() {
  const [mode, setMode] = useState<(typeof variants)[number][0]>("logo");
  const [dark, setDark] = useState(false);
  const [reduced, setReduced] = useState(false);
  const [run, setRun] = useState(0);
  const [visible, setVisible] = useState(!document.hidden);
  useEffect(() => {
    const update = () => setVisible(!document.hidden);
    document.addEventListener("visibilitychange", update);
    return () => document.removeEventListener("visibilitychange", update);
  }, []);
  return <section className="motion-preview" aria-labelledby="motion-preview-title">
    <h1 id="motion-preview-title">پیش‌نمایش حرکت چریوا</h1>
    <div className="motion-preview-controls" role="group" aria-label="طرح حرکت">
      {variants.map(([id, title]) => <button key={id} type="button" aria-pressed={mode === id} onClick={() => setMode(id)}>{title}</button>)}
      <label><input type="checkbox" checked={dark} onChange={event => setDark(event.target.checked)}/> زمینهٔ تیره</label>
      <label><input type="checkbox" checked={reduced} onChange={event => setReduced(event.target.checked)}/> کاهش حرکت</label>
      <button type="button" onClick={() => setRun(value => value + 1)}>اجرای دوباره</button>
    </div>
    <div className="motion-preview-stage" data-mode={mode} data-dark={dark} data-reduced={reduced} data-paused={!visible} key={mode + run}>
      {mode === "logo" ? <div className="motion-wordmark">
        <img src="/brand/open-c-main-symbol.svg" width="70" height="70" alt=""/>
        <img src="/brand/open-c-main.svg" width="204" height="50" alt="چریوا"/>
      </div> : mode === "paid" || mode === "pending" || mode === "failed" ? <OrderPaymentReceipt example receipt={{
        status: mode, order_number: "1000", tracking_number: mode === "paid" ? "900012" : undefined,
        gateway_message: mode === "failed" ? "پرداخت تکمیل نشد. (نمونهٔ محلی)" : undefined,
      }} /> : <LoadingPlaceholder label={mode === "loader" ? "در حال دریافت اطلاعات" : "در حال به‌روزرسانی"}>
        <div className="motion-preview-body">
          {mode === "loader" && <span className="motion-symbol" aria-hidden="true"><img src="/brand/open-c-main-symbol.svg" width="32" height="32" alt=""/></span>}
          <div className="sf-skeleton-lines" aria-hidden="true"><i/><i/><i/></div>
        </div>
      </LoadingPlaceholder>}
    </div>
    <a href="/">بازگشت به خانه</a>
  </section>;
}
