import { useVitrine } from "./storefront-vitrine";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ticketDate, ticketKinds, ticketStatuses, type Ticket, type TicketDetail, type TicketMutation, type TicketOrder, type TicketPage } from "../../../packages/commerce-client/support";
import { call, operationKey, useCommerce } from "./commerce";
import { CommerceShell, RequireLogin } from "./commerce-pages";
import { navigate } from "./navigation";
import "./support.css";

const endpoint = "/storefront/account/support-tickets";

export function CustomerSupportPage({ ticketID, orderNumber }: { ticketID?: string; orderNumber: string }) {
  const { token } = useCommerce();
  return <CommerceShell title={orderNumber ? "پیگیری سفارش" : "پشتیبانی"}>
    <RequireLogin showCartNote={false}>
      {token && <SupportContent token={token} ticketID={ticketID} orderNumber={orderNumber} />}
    </RequireLogin>
  </CommerceShell>;
}

function TicketLinks({ tickets }: { tickets: Ticket[] }) {
  return tickets.length ? <ul className="ticket-list">{tickets.map(t => <li key={t.id}>
    <a href={"/account/support/" + encodeURIComponent(t.id)}>{t.subject}</a>
    <small>{ticketKinds[t.kind]} · {ticketStatuses[t.status]} · {ticketDate(t.updated_at)}</small>
  </li>)}</ul> : <p>هنوز پیامی در این بخش ثبت نشده است.</p>;
}

function SupportContent({ token, ticketID, orderNumber }: { token: string; ticketID?: string; orderNumber: string }) {
  const { name: siteName } = useVitrine();
  const path = ticketID ? endpoint + "/" + encodeURIComponent(ticketID) : endpoint;
  const [detail, setDetail] = useState<TicketDetail>();
  const [order, setOrder] = useState<TicketOrder>();
  const [tickets, setTickets] = useState<Ticket[]>([]);
  const [next, setNext] = useState(0);
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [shipment, setShipment] = useState("");
  const [item, setItem] = useState("");
  const [existing, setExisting] = useState<Ticket>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [reload, setReload] = useState(0);
  const attempt = useRef({ payload: "", key: "" });

  useEffect(() => {
    let current = true;
    setLoading(true);
    setError("");
    const task = ticketID
      ? call<TicketDetail>(path, token).then(r => { if (current) setDetail(r); })
      : orderNumber
        ? call<TicketOrder>("/storefront/account/orders/" + encodeURIComponent(orderNumber) + "/support", token).then(r => { if (current) setOrder(r); })
        : call<TicketPage>(endpoint, token).then(r => { if (current) { setTickets(r.tickets ?? []); setNext(r.next_offset ?? 0); } });
    void task.catch(e => { if (current) setError(e.message); }).finally(() => { if (current) setLoading(false); });
    return () => { current = false; };
  }, [ticketID, orderNumber, path, token, reload]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || (ticketID && !detail)) return;
    setBusy(true);
    setError("");
    setExisting(undefined);
    try {
      const payload = detail
        ? { body, version: detail.version }
        : { subject, body, purchase_id: order?.purchase_id, shipment_id: shipment || undefined, item_id: item || undefined };
      const fingerprint = JSON.stringify(payload);
      if (attempt.current.payload !== fingerprint) attempt.current = { payload: fingerprint, key: operationKey() };
      const result = await call<TicketMutation>(detail ? path + "/reply" : path, token, payload, "POST", attempt.current.key);
      if (result.existing) { setExisting(result); return; }
      attempt.current = { payload: "", key: "" };
      setBody("");
      if (detail) setReload(v => v + 1);
      else navigate("/account/support/" + encodeURIComponent(result.id));
    } catch (e) { setError(e instanceof Error ? e.message : "ارسال پیام ممکن نشد."); }
    finally { setBusy(false); }
  }

  async function older() {
    setError("");
    setBusy(true);
    try {
      if (detail?.next_before) {
        const r = await call<TicketDetail>(path + "?before=" + detail.next_before, token);
        setDetail(previous => previous && ({ ...previous, next_before: r.next_before, messages: [...(r.messages ?? []), ...(previous.messages ?? [])] }));
      } else if (next) {
        const r = await call<TicketPage>(endpoint + "?offset=" + next, token);
        setTickets(previous => [...previous, ...(r.tickets ?? []).filter(t => !previous.some(old => old.id === t.id))]);
        setNext(r.next_offset ?? 0);
      }
    } catch (e) { setError(e instanceof Error ? e.message : "دریافت پیام‌ها ممکن نشد."); }
    finally { setBusy(false); }
  }

  const options = order?.shipments?.find(s => s.id === shipment)?.items ?? [];
  return <div className="customer-support">
    <nav className="buy-account-nav" aria-label="حساب و پشتیبانی">
      <a href="/account">حساب کاربری</a><a href="/account/orders">سفارش‌ها</a><a href="/account/support" aria-current={!orderNumber && !ticketID ? "page" : undefined}>پیام‌های پشتیبانی</a>
    </nav>
    {error && <div className="buy-error" role="alert">{error} <button type="button" className="buy-secondary" disabled={busy || loading} onClick={() => setReload(v => v + 1)}>تازه‌سازی</button></div>}
    {loading && <p role="status">در حال دریافت اطلاعات پشتیبانی…</p>}
    {detail && <section className="buy-panel ticket-panel">
      <h2>{detail.subject}</h2><p>{ticketKinds[detail.kind]} · {ticketStatuses[detail.status]}</p>
      {detail.purchase_number && <p><a href={"/account/orders/" + encodeURIComponent(detail.purchase_number)}>سفارش {detail.purchase_number}</a>{detail.related_label && " · " + detail.related_label}</p>}
      {detail.next_before ? <button className="buy-secondary" type="button" onClick={older} disabled={busy || loading}>پیام‌های قبلی</button> : null}
      <ol className="ticket-messages">{detail.messages?.map(m => <li key={m.id} data-author={m.author}><strong>{m.author === "customer" ? "شما" : "پشتیبانی " + siteName}</strong><time dateTime={m.created_at}>{ticketDate(m.created_at)}</time><p>{m.body}</p></li>)}</ol>
    </section>}
    {!ticketID && (!orderNumber || order) && <section className="buy-panel ticket-panel">
      <h2>{order ? "پیام‌های سفارش " + order.purchase_number : "همه پیام‌های من"}</h2>
      {!loading && <TicketLinks tickets={order ? order.tickets ?? [] : tickets} />}
      {!order && next > 0 && <button className="buy-secondary" type="button" onClick={older} disabled={busy || loading}>پیام‌های بیشتر</button>}
    </section>}
    {detail?.status === "closed" && <p className="buy-panel">این گفت‌وگو بسته شده است و امکان پاسخ ندارد.</p>}
    {(detail ? detail.status !== "closed" : !ticketID && (!orderNumber || order)) && <form className="buy-panel ticket-panel" onSubmit={submit}>
      <h2>{detail ? "پاسخ شما" : order ? "ثبت پیگیری سفارش" : "ثبت پرسش عمومی"}</h2>
      {!detail && <label className="buy-field">موضوع<input required maxLength={120} value={subject} onChange={e => setSubject(e.target.value)} /></label>}
      {order && !!order.shipments?.length && <label className="buy-field">مرسوله (اختیاری)
        <select value={shipment} onChange={e => { setShipment(e.target.value); setItem(""); }}>
          <option value="">کل سفارش</option>{order.shipments.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}
        </select>
      </label>}
      {!!options.length && <label className="buy-field">کالا (اختیاری)
        <select value={item} onChange={e => setItem(e.target.value)}><option value="">کل مرسوله</option>{options.map(i => <option key={i.id} value={i.id}>{i.name}</option>)}</select>
      </label>}
      <label className="buy-field">متن پیام<textarea required rows={5} maxLength={2500} value={body} onChange={e => setBody(e.target.value)} /></label>
      <button className="buy-primary" disabled={busy || loading} type="submit">{busy ? "در حال ارسال…" : "ارسال پیام"}</button>
      {existing && <p role="status">پیگیری بازی با همین موضوع دارید. <a href={"/account/support/" + encodeURIComponent(existing.id)}>ادامه در همان گفت‌وگو</a></p>}
    </form>}
  </div>;
}
