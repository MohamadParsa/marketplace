import { useVitrine } from "./storefront-vitrine";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { CommerceShell } from "./commerce-pages";
import { call, CommerceError, useCommerce } from "./commerce";
import { Modal } from "./components";

type Choices = {stock:boolean;discount:boolean;cheaper:boolean};
type AlertState = Choices & {available:boolean;email?:string;email_ready:boolean;verified:boolean;price:number|null};
const empty: Choices = {stock:false,discount:false,cheaper:false};
const enabled = (choices:Choices) => choices.stock || choices.discount || choices.cheaper;
const visibleChoices = (state:AlertState): Choices =>
  state.available ? {stock:false,discount:state.discount,cheaper:state.cheaper} : {...empty,stock:state.stock};

export function ProductAlertButton({product,variant}:{product:string;variant:string}) {
  const {token} = useCommerce();
  const [open,setOpen] = useState(false);
  const [active,setActive] = useState(false);
  return <>
    <button className={"pdp-gallery-button"+(active?" is-alert-active":"")} type="button" aria-label="اعلان موجودی و قیمت" title="اعلان موجودی و قیمت" aria-haspopup="dialog" onClick={()=>setOpen(true)}>
      <svg viewBox="0 0 24 24" width="23" height="23" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M18 8a6 6 0 1 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9m-8 12a2 2 0 0 0 4 0" />
      </svg>
    </button>
    {open && <ProductAlertDialog key={token} token={token} product={product} variant={variant} onClose={()=>setOpen(false)} onStatus={setActive} />}
  </>;
}

function ProductAlertDialog({token,product,variant,onClose,onStatus}: {
  token:string;product:string;variant:string;onClose:()=>void;onStatus:(active:boolean)=>void;
}) {
  const [state,setState]=useState<AlertState>();
  const [choices,setChoices]=useState<Choices>(empty);
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState("");
  const [notice,setNotice]=useState("");
  const running=useRef(false);
  const path = "/storefront/account/product-alerts/" + encodeURIComponent(product) + (variant?"?variant="+encodeURIComponent(variant):"");
  useEffect(()=>{
    if (!token) return;
    let active=true;
    void call<AlertState>(path,token).then(next=>{
      if (!active) return;
      setState(next);setChoices(visibleChoices(next));onStatus(enabled(next));
    }).catch(error=>{ if (active) setError(error.message); });
    return ()=>{active=false;};
  },[path,token,onStatus]);
  async function save(next: Choices) {
    if (running.current) return;
    running.current=true;setBusy(true);setError("");setNotice("");
    try {
      const updated=await call<AlertState>(path,token,next,"PUT");
      setState(updated);setChoices(visibleChoices(updated));onStatus(enabled(updated));
      setNotice(!enabled(updated)?"اعلان برای این انتخاب لغو شد.":updated.verified?"اعلان ایمیلی ذخیره شد.":"اعلان ثبت شد. برای فعال شدن، پیوند تأیید را در ایمیل باز کنید.");
    } catch (e) {
      setError(e instanceof Error?e.message:"اعلان ذخیره نشد.");
      if (e instanceof CommerceError && e.status===409) {
        const updated=await call<AlertState>(path,token).catch(()=>undefined);
        if (updated) {setState(updated);setChoices(visibleChoices(updated));}
      }
    } finally { running.current=false;setBusy(false); }
  }
  function submit(e: FormEvent) { e.preventDefault();void save(choices); }
  return <Modal title="اعلان موجودی و قیمت" onClose={onClose} busy={busy} className="product-alert-modal">
    {!token ? <p>برای تنظیم اعلان ایمیلی وارد حساب شوید. <a className="buy-link" href={"/login?return="+encodeURIComponent(location.pathname+location.search)}>ورود به حساب</a></p>
      : !state && !error ? <p role="status">دریافت وضعیت اعلان…</p> : null}
    {error && <p className="buy-error" role="alert">{error}</p>}
    {state && <>
      {!state.email_ready && <p role="status">ارسال ایمیل اعلان در حال حاضر فعال نیست.</p>}
      {state.email_ready && !state.email && <p>برای دریافت اعلان، ابتدا ایمیل خود را ثبت کنید. <a className="buy-link" href="/account">حساب کاربری</a></p>}
      {state.email_ready && state.email && <>
        <p>اعلان این انتخاب فقط به ایمیل <bdi dir="ltr">{state.email}</bdi> می‌رود.</p>
        {!state.verified && enabled(state) && <p>در انتظار تأیید ایمیل هستید.</p>}
        <form onSubmit={submit}>
          <fieldset disabled={busy}>
            <legend>چه زمانی خبر بدهیم؟</legend>
            {state.available ? <>
              <label><input type="checkbox" checked={choices.discount} onChange={e=>setChoices({...choices,discount:e.target.checked})} /> وقتی تخفیف تازه خورد</label>
              <label><input type="checkbox" checked={choices.cheaper} onChange={e=>setChoices({...choices,cheaper:e.target.checked})} /> وقتی قیمت نقدی پایین‌تر آمد</label>
            </> : <label><input type="checkbox" checked={choices.stock} onChange={e=>setChoices({...choices,stock:e.target.checked})} /> وقتی دوباره موجود شد</label>}
            <button type="submit" className="buy-primary" disabled={!enabled(choices)}>
              {!state.verified && enabled(state) ? "ذخیره یا ارسال دوبارهٔ تأیید" : "ذخیرهٔ اعلان"}
            </button>
          </fieldset>
        </form>
      </>}
      {enabled(state) && <button className="buy-link" type="button" disabled={busy} onClick={()=>void save(empty)}>لغو اعلان این انتخاب</button>}
    </>}
    {notice && <p role="status">{notice}</p>}
  </Modal>;
}

export function ProductAlertConfirm() {
  const { name: siteName } = useVitrine();
  const [token] = useState(()=>new URLSearchParams(location.hash.slice(1)).get("token") ?? "");
  const [status,setStatus] = useState<"ready"|"busy"|"confirmed">("ready");
  const [error,setError] = useState("");
  const working=useRef(false);
  async function confirm() {
    if (!token || working.current) return;
    working.current=true;setStatus("busy");setError("");
    try {
      await call("/storefront/product-alerts/confirm","",{token});
      history.replaceState(history.state,"",location.pathname);
      setStatus("confirmed");
    } catch (e) {
      setError(e instanceof Error?e.message:"تأیید ایمیل انجام نشد.");
      setStatus("ready");
    } finally { working.current=false; }
  }
  return <CommerceShell title="تأیید ایمیل اعلان‌ها">
    <section className="buy-panel product-alert-confirm">
      {status==="confirmed" ? <p role="status">ایمیل تأیید شد و اعلان‌های ثبت‌شده فعال شدند.</p>
        : !token ? <p>پیوند تأیید ایمیل ناقص است.</p>
          : <><p>برای فعال کردن اعلان‌هایی که در {siteName} ثبت کردید، ایمیل را تأیید کنید.</p>
            <button className="buy-primary" type="button" disabled={status==="busy"} onClick={()=>void confirm()}>تأیید ایمیل</button></>}
      {error && <p className="buy-error" role="alert">{error}</p>}
    </section>
  </CommerceShell>;
}
