import { Alert, Box, Button, MenuItem, Paper, Stack, TextField, Typography } from "@mui/material";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { ticketDate, ticketKinds, ticketStatuses, type TicketDetail, type TicketPage } from "../../../../../packages/commerce-client/support";
import { ChatBubbleOutline, ReceiptLongOutlined } from "@mui/icons-material";
import { WorkNavigation, WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import { useWorkspace } from "../../shared/workspace";
import { PageHeader, Status } from "../../shared/components";
import { apiRequest } from "../../shared/api";

const endpoint = "/backoffice/support-tickets";

export function SupportTicketsPage({ token }: { token: string }) {
  const { id } = useParams();
  return id ? <TicketConversation key={id} id={id} token={token} /> : <TicketQueue token={token} />;
}

function TicketQueue({ token }: { token: string }) {
  const { can } = useWorkspace();
  const [params,setParams] = useSearchParams();
  const filter = params.get("q") ?? "";
  const status = params.get("status") ?? "";
  const kind = params.get("kind") ?? "";
  const [draft,setDraft] = useState(filter);
  useEffect(() => setDraft(filter),[filter]);
  const [offset, setOffset] = useState(0);
  const [next, setNext] = useState(0);
  const [rows, setRows] = useState<TicketPage["tickets"]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [refresh, setRefresh] = useState(0);

  useEffect(() => {
    setOffset(0);
  }, [status,kind,filter]);

  useEffect(() => {
    let current = true;
    setLoading(true);
    setError("");
    const params = new URLSearchParams({ status, kind, q: filter, offset: String(offset) });
    void apiRequest<TicketPage>(endpoint + "?" + params, token)
      .then(r => {
        if (!current) return;
        setRows(old => offset ? [...old, ...r.tickets.filter(t => !old.some(o => o.id === t.id))] : r.tickets);
        setNext(r.next_offset ?? 0);
      })
      .catch(e => { if (current) setError(e.message); })
      .finally(() => { if (current) setLoading(false); });
    return () => { current = false; };
  }, [status, kind, filter, offset, refresh, token]);

  function change(part: Record<string,string>) {
    setOffset(0);
    const nextParams = new URLSearchParams(params);
    Object.entries(part).forEach(([key,value]) => value ? nextParams.set(key,value) : nextParams.delete(key));
    setParams(nextParams);
  }

  return <>
    <PageHeader title="پشتیبانی و تیکت‌ها" description="پرسش مشتری و پیگیری سفارش، از اولین پیام تا نتیجهٔ رسیدگی"
      action={<>
        {can("support.cases.read","support") && <Button component={Link} to="/support" variant="outlined">پرونده‌های مرجوعی</Button>}
        {can("assignments.read","support") && <Button component={Link} to="/assignments" variant="outlined">تأمین جایگزین</Button>}
      </>}/>
    <WorkQueue title="صف رسیدگی به تیکت‌ها" busy={loading} error={error}
      navigation={<WorkNavigation label="نوع تیکت" items={[
        {to:ticketFilterPath(params,""),label:"همهٔ تیکت‌ها",current:!kind},
        {to:ticketFilterPath(params,"general"),label:"پرسش عمومی",current:kind==="general"},
        {to:ticketFilterPath(params,"order"),label:"پیگیری سفارش",current:kind==="order"},
      ]}/>}
      filters={<form className="work-filter-bar" aria-label="فیلترهای تیکت" onSubmit={event => {event.preventDefault();change({q:draft.trim()});}}>
        <TextField placeholder="عنوان تیکت یا شماره سفارش" inputProps={{"aria-label":"جست‌وجوی تیکت",maxLength:120}} value={draft} onChange={event=>setDraft(event.target.value)}/>
        <Button type="submit" variant="outlined">جست‌وجو</Button>
        <TextField select label="وضعیت" value={status} SelectProps={{displayEmpty:true}} onChange={event=>change({status:event.target.value})}>
          <MenuItem value="">همهٔ وضعیت‌ها</MenuItem>
          {Object.entries(ticketStatuses).map(([id,name])=><MenuItem key={id} value={id}>{name}</MenuItem>)}
        </TextField>
        {(status || kind || filter) && <Button onClick={()=>change({status:"",kind:"",q:""})}>پاک‌کردن</Button>}
        <Button onClick={()=>{setOffset(0);setRefresh(value=>value+1);}}>به‌روزرسانی</Button>
      </form>}
      empty={!rows.length ? <><b>{status||kind||filter?"تیکتی با این فیلترها پیدا نشد.":"هنوز تیکتی ثبت نشده است."}</b><p>{status||kind||filter?"فیلترها را پاک کنید تا همهٔ تیکت‌ها دیده شوند.":"پرسش‌ها و پیگیری‌های جدید مشتریان در همین فهرست ظاهر می‌شوند."}</p></> : undefined}
      footer={next>0 && <Button onClick={()=>setOffset(next)} disabled={loading}>تیکت‌های بیشتر</Button>}>
      {rows.map(ticket => <WorkQueueRow key={ticket.id}
        icon={ticket.kind === "order" ? <ReceiptLongOutlined/> : <ChatBubbleOutline/>}
        title={<Link to={"/support-tickets/"+encodeURIComponent(ticket.id)}>{ticket.subject}</Link>}
        description={<>{ticketKinds[ticket.kind]}{ticket.purchase_number && " · سفارش "+ticket.purchase_number} · {ticketDate(ticket.updated_at)}</>}
        status={<Status value={ticket.status} text={ticketStatuses[ticket.status]}/>}
        action={<Button component={Link} variant={ticket.status==="new"?"contained":"outlined"}
          to={"/support-tickets/"+encodeURIComponent(ticket.id)}>{ticket.status==="closed"?"مشاهدهٔ گفت‌وگو":"باز کردن و پاسخ"}</Button>}/>)}
    </WorkQueue>
  </>;
}

function ticketFilterPath(current: URLSearchParams, kind: string) {
  const next = new URLSearchParams(current);
  if (kind) next.set("kind",kind);
  else next.delete("kind");
  return "/support-tickets" + (next.size ? "?"+next : "");
}

function TicketConversation({ token, id }: { token: string; id: string }) {
  const path = endpoint + "/" + encodeURIComponent(id);
  const [ticket, setTicket] = useState<TicketDetail>();
  const [status, setStatus] = useState<TicketDetail["status"]>("new");
  const [assignee, setAssignee] = useState("");
  const [body, setBody] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [refresh, setRefresh] = useState(0);
  const attempts = useRef<Record<string, { payload: string; key: string }>>({});

  useEffect(() => {
    let current = true;
    setLoading(true);
    setError("");
    void apiRequest<TicketDetail>(path, token)
      .then(r => { if (current) { setTicket(r); setStatus(r.status); setAssignee(r.assignee ?? ""); } })
      .catch(e => { if (current) setError(e.message); })
      .finally(() => { if (current) setLoading(false); });
    return () => { current = false; };
  }, [path, token, refresh]);

  async function submit(event: FormEvent, action: "reply" | "update") {
    event.preventDefault();
    if (!ticket || busy) return;
    if (action === "update" && status === "closed" && !window.confirm("با بستن این تیکت امکان پاسخ از هر دو طرف غیرفعال می‌شود. تیکت بسته شود؟")) return;
    setError("");
    setNotice("");
    setBusy(true);
    try {
      const payload = action === "reply" ? { body, version: ticket.version } : { status, assignee, version: ticket.version };
      const fingerprint = JSON.stringify(payload);
      if (attempts.current[action]?.payload !== fingerprint) attempts.current[action] = { payload: fingerprint, key: crypto.randomUUID() };
      await apiRequest(action === "reply" ? path + "/reply" : path, token, payload, attempts.current[action].key, action === "reply" ? "POST" : "PATCH");
      delete attempts.current[action];
      if (action === "reply") setBody("");
      setNotice(action === "reply" ? "پاسخ به مشتری ارسال شد." : "وضعیت و مسئول تیکت ذخیره شد.");
      setRefresh(v => v + 1);
    } catch (e) { setError(e instanceof Error ? e.message : "ذخیره انجام نشد."); }
    finally { setBusy(false); }
  }

  async function older() {
    if (!ticket?.next_before) return;
    setBusy(true);
    setError("");
    try {
      const r = await apiRequest<TicketDetail>(path + "?before=" + ticket.next_before, token);
      setTicket(old => old && ({ ...old, next_before: r.next_before, messages: [...(r.messages ?? []), ...(old.messages ?? [])] }));
    } catch (e) { setError(e instanceof Error ? e.message : "دریافت پیام‌ها ممکن نشد."); }
    finally { setBusy(false); }
  }

  if (!ticket) return error
    ? <Alert severity="error" action={<Button onClick={() => setRefresh(value=>value+1)}>تلاش دوباره</Button>}>{error}</Alert>
    : <Typography role="status">در حال دریافت گفت‌وگو…</Typography>;
  return <>
    <PageHeader title={ticket.subject} description={ticketKinds[ticket.kind]}
      action={<Button component={Link} to="/support-tickets" variant="outlined">بازگشت به تیکت‌ها</Button>}/>
    {error && <Alert severity="error" action={<Button disabled={busy || loading} onClick={() => setRefresh(value=>value+1)}>تازه‌سازی</Button>}>{error}</Alert>}
    {notice && <Alert severity="success">{notice}</Alert>}
    <div className="work-split">
      <div className="work-stack">
      <Paper variant="outlined" sx={{ p: 2 }}>
        <Stack spacing={1.25}>
          <Typography variant="h6" component="h2">گفت‌وگو با مشتری</Typography>
          {ticket.next_before ? <Button onClick={older} disabled={busy || loading} sx={{ alignSelf: "start" }}>پیام‌های قبلی</Button> : null}
          {ticket.messages?.map(m => <Box key={m.id} sx={{ bgcolor: m.author === "support" ? "action.hover" : "background.default", border: 1, borderColor: "divider", borderRadius: 2, p: 2 }}>
            <Typography variant="subtitle2">{m.author === "customer" ? "مشتری" : "پشتیبانی"} · {ticketDate(m.created_at)}</Typography>
            <Typography sx={{ mt: 0.75, whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{m.body}</Typography>
          </Box>)}
        </Stack>
      </Paper>
      {ticket.status === "closed" ? <Alert severity="info">تیکت بسته شده است.</Alert> : <>
        <Paper variant="outlined" sx={{ p: 2 }}>
          <Stack component="form" onSubmit={e => submit(e, "reply")} spacing={1.5}>
            <TextField label="پاسخ به مشتری" required multiline minRows={4} value={body} inputProps={{ maxLength: 2500 }} onChange={e => setBody(e.target.value)} />
            <Button type="submit" variant="contained" disabled={busy || loading || !body.trim()} sx={{ alignSelf: "start" }}>ارسال پاسخ</Button>
          </Stack>
        </Paper>
      </>}
      </div>
      <aside className="work-stack">
        <section className="panel work-record-side">
          <h2>پروندهٔ تیکت</h2>
          <dl className="work-record-facts">
            <div><dt>وضعیت</dt><dd><Status value={ticket.status} text={ticketStatuses[ticket.status]}/></dd></div>
            <div><dt>شناسه</dt><dd dir="ltr">{ticket.id}</dd></div>
            {ticket.purchase_id && <div><dt>سفارش مرتبط</dt><dd><Link to={"/orders/"+encodeURIComponent(ticket.purchase_id)}>سفارش {ticket.purchase_number}</Link>{ticket.related_label && <small>{ticket.related_label}</small>}{ticket.display_related_label && <small>نمایش در سایت · {ticket.display_related_label}</small>}</dd></div>}
          </dl>
          {ticket.cases?.map(item=><Link className="work-side-link" key={item.id} to={"/support?case="+encodeURIComponent(item.id)}>{item.name}</Link>)}
        </section>
        {ticket.status !== "closed" && <Paper variant="outlined" sx={{ p: 2 }}>
          <Stack component="form" onSubmit={e => submit(e, "update")} spacing={1.5}>
            <TextField select label="مسئول پیگیری" value={assignee} onChange={e => setAssignee(e.target.value)} sx={{ minWidth: 185 }}>
              <MenuItem value="">بدون مسئول</MenuItem>
              {ticket.staff?.map(s => <MenuItem key={s.id} value={s.id}>{s.name}</MenuItem>)}
              {assignee && !ticket.staff?.some(s => s.id === assignee) && <MenuItem value={assignee} disabled>مسئول غیرفعال</MenuItem>}
            </TextField>
            <TextField select label="وضعیت" value={status} onChange={e => setStatus(e.target.value as TicketDetail["status"])} sx={{ minWidth: 185 }}>
              {Object.entries(ticketStatuses).map(([v, name]) => <MenuItem key={v} value={v}>{name}</MenuItem>)}
            </TextField>
            <Button type="submit" variant="outlined" disabled={busy || loading || (status === ticket.status && assignee === (ticket.assignee ?? ""))}>ذخیره تغییرات</Button>
          </Stack>
        </Paper>}
      </aside>
    </div>
  </>;
}
