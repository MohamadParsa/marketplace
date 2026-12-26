import { useRef, useState, type FormEvent } from "react";
import { addressText, persianText } from "../../../../../packages/commerce-client/presentation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Checkbox, FormControlLabel, Stack, TextField } from "@mui/material";
import { api, ApiError } from "../../shared/api";
import { useWorkspace } from "../../shared/workspace";
import { ChoiceField } from "../../shared/option-select";
import { DataTable, Status } from "../../shared/components";
import { dateTime } from "../../shared/format";
import { label } from "../../../../../packages/commerce-client/types";
import { PurchaseRequests, PurchaseHistory } from "./order-requests-panel";
import { orderStageHelp } from "../../../../../packages/commerce-client/order-stage-help";

export const orderActionLabels: Record<string,string> = {
  start: "شروع پردازش سفارش", supply: "تأیید تأمین تمام اقلام", pack: "شروع آماده‌سازی",
  ship: "ثبت ارسال به حمل‌کننده", deliver: "تأیید دریافت مشتری",
  "configure-dispatch": "تعیین نوع شناسه ارسال", correct: "اصلاح مشخصات ارسال با دلیل",
};

export function OrderOperationsPanel({ id, onChanged, inOrderRecord = false }: {
  id: string;
  onChanged?: () => void | Promise<void>;
  inOrderRecord?: boolean;
}) {
  const { authToken, surface } = useWorkspace();
  const cache = useQueryClient();
  const queryKey = ["order-operations",authToken,surface,id];
  const query = useQuery({ queryKey, queryFn: () => api.orderOperations(authToken,id,surface) });
  const [chosen,setChosen] = useState("");
  const [reason,setReason] = useState("");
  const [codes,setCodes] = useState<string>();
  const [policy,setPolicy] = useState("");
  const [allItems,setAllItems] = useState(false);
  const [busy,setBusy] = useState(false);
  const [error,setError] = useState("");
  const pending = useRef<{ signature:string;key:string }>();
  const running = useRef(false);
  const data = query.data;
  const action = data?.allowed_actions.includes(chosen) ? chosen : data?.allowed_actions[0] ?? "";
  const requiresReason = ["deliver","configure-dispatch","correct"].includes(action);
  const requiresCodes = ["ship","correct"].includes(action) && ["tracking","delivery"].includes(data?.dispatch_identifier ?? "");
  const identifiers = codes ?? data?.identifiers?.join("\n") ?? "";

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!data || running.current || !action) return;
    const input = { version:data.version, action, reason:reason.trim(), all_items:allItems,
      identifiers: ["ship","correct"].includes(action) ? identifiers.split(/\r?\n/).map(s => s.trim()).filter(Boolean) : [],
      dispatch_identifier: action === "configure-dispatch" ? policy : undefined };
    const signature = JSON.stringify(input);
    if (pending.current?.signature !== signature) pending.current = { signature,key:crypto.randomUUID() };
    running.current = true;setBusy(true);setError("");
    try {
      const result = await api.transitionOrder(authToken,id,surface,input,pending.current.key);
      cache.setQueryData(queryKey,result);
      pending.current = undefined;setReason("");setCodes(undefined);setAllItems(false);setChosen("");
      await cache.invalidateQueries({ queryKey:["workspace"] });
      await onChanged?.();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "ثبت عملیات انجام نشد.");
      if (cause instanceof ApiError && cause.status === 409) { pending.current = undefined; await query.refetch(); }
    } finally { running.current = false;setBusy(false); }
  }

  return <section className="panel order-operations-panel" aria-label="عملیات مرسوله">
    {!inOrderRecord && <h2>{data?`سفارش ${persianText(data.purchase_number)} · ${data.store_name}`:"عملیات مرسوله"}</h2>}
    {query.isPending && <p role="status">دریافت وضعیت مرسوله…</p>}
    {query.error && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>{query.error.message}</Alert>}

    {data && <Stack spacing={2}>
      {inOrderRecord && <div className="order-stage-summary">
        <Status value={data.status} text={label(data.status)}/>
        <b>{orderStageHelp[data.status] || "وضعیت و اقدام بعدی همین سفارش را در ادامه بررسی کنید."}</b>
      </div>}
      <div className="work-editor-layout">
        <section className="work-editor-main" aria-label="اقدام فعلی مرسوله">
          <h2>اقدام فعلی</h2>
          {inOrderRecord && <section className="seller-order-items" aria-label="اقلام سفارش">
            <h3>اقلام این مرسوله</h3>
            <DataTable rows={data.items ?? []} searchable={false} showExport={false} columns={[
              { title: "کالا", render: row => <b>{row.name}</b> },
              { title: "تعداد", render: row => row.quantity.toLocaleString("fa-IR") + " عدد" },
              { title: "وضعیت", render: row => <Status value={row.status} text={label(row.status)}/> },
            ]}/>
          </section>}
          {!inOrderRecord && orderStageHelp[data.status] && <p className="order-stage-help">{orderStageHelp[data.status]}</p>}
      {action ? <form onSubmit={submit} className="order-operation-form">
        {data.allowed_actions.length > 1 && <ChoiceField label="اقدام عملیاتی" value={action} disabled={busy} options={data.allowed_actions.map(id => ({ id,name:orderActionLabels[id] ?? id }))} onChange={value => { setChosen(value);setAllItems(false); }} />}
        {action === "configure-dispatch" && <ChoiceField label="نوع شناسه ارسال" required clearLabel="انتخاب کنید" value={policy} disabled={busy} options={[{id:"tracking",name:"کد رهگیری"},{id:"delivery",name:"کد تحویل"},{id:"none",name:"بدون کد"}]} onChange={setPolicy} />}
        {requiresCodes && <TextField label={data.dispatch_identifier === "delivery" ? "کدهای تحویل؛ هر کد در یک سطر" : "کدهای رهگیری؛ هر کد در یک سطر"} required value={identifiers} onChange={e => setCodes(e.target.value)} multiline minRows={2} disabled={busy} inputProps={{dir:"ltr",maxLength:3200}} />}
        <TextField size="small" label={requiresReason ? "دلیل ثبت / اصلاح" : "توضیح عملیات"} required={requiresReason} value={reason} onChange={e => setReason(e.target.value)} disabled={busy} multiline minRows={1} maxRows={4} inputProps={{maxLength:1000}} />
        <p className="order-operation-help">{action === "start" ? "پردازش همین مرسوله آغاز می‌شود؛ سایر فروشگاه‌ها مستقل هستند." : action === "supply" ? "تأیید کنید تمام اقلام باقی‌مانده تأمین شده‌اند؛ پس از ثبت، آماده‌سازی قابل انجام است." : action === "pack" ? "با ثبت این مرحله، آماده‌سازی اقلام آغاز می‌شود." : action === "ship" ? "پس از تحویل تمام اقلام به حمل‌کننده ثبت کنید؛ کدهای الزامی روش حمل را وارد کنید." : action === "deliver" ? "فقط پس از تأیید واقعی دریافت تمام اقلام ثبت کنید؛ کد تحویل به‌تنهایی اثبات دریافت نیست." : "مشخصات ارسال با حفظ سابقه و دلیل شما اصلاح می‌شود."}</p>
        {["ship","deliver"].includes(action) && <FormControlLabel control={<Checkbox checked={allItems} disabled={busy} onChange={e => setAllItems(e.target.checked)} />} label={action === "ship" ? "تمام اقلام باقی‌مانده این مرسوله به حمل‌کننده تحویل شده‌اند." : "دریافت تمام اقلام این مرسوله توسط مشتری تأیید شده است."} />}
        <Button type="submit" variant="contained" disabled={busy || requiresReason && !reason.trim() || requiresCodes && !identifiers.trim() || ["ship","deliver"].includes(action) && !allItems || action === "configure-dispatch" && !policy}>{orderActionLabels[action]}</Button>
      </form> : <p>اقدام بعدی در این مرحله یا در محدوده دسترسی شما وجود ندارد.</p>}
      {error && <Alert severity="error">{error}</Alert>}

        </section>
        <aside className="work-editor-preview" aria-label="وضعیت مرسوله">
          <h3>وضعیت مرسوله</h3>
          <dl>
            <div><dt>سفارش</dt><dd>{label(data.order_status)}</dd></div>
            <div><dt>پرداخت</dt><dd>{label(data.payment_status)}</dd></div>
            <div><dt>روش تحویل</dt><dd>{data.shipping_name || "—"}</dd></div>
            <div><dt>قدم بعد</dt><dd>{orderActionLabels[action] || "اقدامی در این مرحله در دسترس نیست"}</dd></div>
          </dl>
          {!!data.identifiers?.length && <p>{data.dispatch_identifier === "delivery" ? "کد تحویل" : "کد رهگیری"} <bdi>{data.identifiers.join("، ")}</bdi></p>}
      {data.address ? <section><h3>اطلاعات لازم برای تحویل</h3><p>{data.address.recipient} · <bdi dir="ltr">{data.address.phone}</bdi></p><p>{addressText(data.address)} · کد پستی <bdi dir="ltr">{data.address.postal_code}</bdi></p></section> : surface === "seller" && <Alert severity="info">اطلاعات گیرنده پس از تأیید تأمین تمام اقلام این مرسوله نمایش داده می‌شود.</Alert>}
      {!data.dispatch_identifier && data.payment_status === "paid" && <Alert severity="info">نوع شناسه ارسال در اطلاعات ثبت‌شدهٔ این مرسوله موجود نیست؛ ادمین باید پیش از ارسال، آن را با دلیل مشخص کند. نام روش حمل تعیین‌کننده نوع کد نیست.</Alert>}
      {!!data.events.length && <details><summary>تاریخچه عملیات مرسوله</summary>{data.events.map((event,index) => <div key={event.id ?? index}><p>{dateTime(event.at)} · {label(event.action)} · {label(event.from)} ← {label(event.to)}{event.reason ? " · " + event.reason : ""}</p>{event.customer_description&&<p>{event.customer_description}</p>}</div>)}</details>}

        </aside>
      </div>
      {surface === "seller" && <PurchaseRequests id={data.purchase_id}/>}
      {surface === "seller" && <PurchaseHistory id={data.purchase_id} version={data.version}/>}
    </Stack>}
  </section>;
}
