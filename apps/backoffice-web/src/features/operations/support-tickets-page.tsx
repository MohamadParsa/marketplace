import { Alert, Box, Button, Chip, MenuItem, Paper, Stack, TextField, Typography } from "@mui/material";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { ticketDate, ticketKinds, ticketStatuses, type TicketDetail, type TicketPage } from "../../../../../packages/commerce-client/support";
import { apiRequest } from "../../shared/api";

const endpoint = "/backoffice/support-tickets";

export function SupportTicketsPage({ token }: { token: string }) {
  const { id } = useParams();
  return id ? <TicketConversation key={id} id={id} token={token} /> : <TicketQueue token={token} />;
}

function TicketQueue({ token }: { token: string }) {
  const [params] = useSearchParams();
  const initialSearch = params.get("q") ?? "";
  const [status, setStatus] = useState("");
  const [kind, setKind] = useState("");
  const [draft, setDraft] = useState(initialSearch);
  const [filter, setFilter] = useState(initialSearch);
  const [offset, setOffset] = useState(0);
  const [next, setNext] = useState(0);
  const [rows, setRows] = useState<TicketPage["tickets"]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [refresh, setRefresh] = useState(0);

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

  function search(e: FormEvent) { e.preventDefault(); setOffset(0); setFilter(draft.trim()); setRefresh(v => v + 1); }

  return <Stack spacing={2}>
    <Typography variant="h5" component="h1">تیکت‌های مشتریان</Typography>
    <p className="muted">گفت‌وگو با مشتری دربارهٔ پرسش عمومی یا پیگیری سفارش</p>
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Box
        component="form"
        aria-label="فیلترهای تیکت"
        onSubmit={search}
        sx={{
          display: "grid",
          gridTemplateColumns: {
            xs: "minmax(0, 1fr)",
            sm: "repeat(2, minmax(0, 1fr))",
            lg: "minmax(0, 2fr) minmax(0, 1fr) minmax(0, 1fr) auto",
          },
          alignItems: "end",
          gap: 1.5,
        }}
      >
        <TextField
          id="ticket-search-query"
          fullWidth
          label="عنوان، شماره سفارش یا شناسه تیکت"
          size="small"
          value={draft}
          inputProps={{ maxLength: 120 }}
          onChange={e => setDraft(e.target.value)}
        />
        <TextField
          id="ticket-search-status"
          select
          fullWidth
          value={status}
          label="وضعیت"
          size="small"
          SelectProps={{ displayEmpty: true }}
          onChange={e => { setOffset(0); setStatus(e.target.value); }}
        >
          <MenuItem value="">همه وضعیت‌ها</MenuItem>
          {Object.entries(ticketStatuses).map(([v, name]) => <MenuItem key={v} value={v}>{name}</MenuItem>)}
        </TextField>
        <TextField
          id="ticket-search-kind"
          select
          fullWidth
          value={kind}
          label="نوع تیکت"
          size="small"
          SelectProps={{ displayEmpty: true }}
          onChange={e => { setOffset(0); setKind(e.target.value); }}
        >
          <MenuItem value="">همه نوع‌ها</MenuItem>
          {Object.entries(ticketKinds).map(([v, name]) => <MenuItem key={v} value={v}>{name}</MenuItem>)}
        </TextField>
        <Button type="submit" variant="outlined" sx={{ minHeight: 42, px: 2, whiteSpace: "nowrap" }}>
          جست‌وجو
        </Button>
      </Box>
    </Paper>
    {error && <Alert severity="error" action={<Button onClick={() => setRefresh(v => v + 1)}>تلاش دوباره</Button>}>{error}</Alert>}
    {loading && <Typography role="status">در حال دریافت تیکت‌ها…</Typography>}
    {!loading && !error && !rows.length && <Alert severity="info">تیکتی با این فیلترها پیدا نشد.</Alert>}
    {!error && (!loading || offset > 0) && rows.map(t => <Paper key={t.id} variant="outlined" sx={{ p: 2 }}>
      <Stack direction={{ xs: "column", sm: "row" }} justifyContent="space-between" alignItems={{ sm: "center" }} spacing={1}>
        <Box sx={{ overflowWrap: "anywhere" }}>
          <Link to={"/support-tickets/" + encodeURIComponent(t.id)}>{t.subject}</Link>
          <Typography variant="body2">{ticketKinds[t.kind]}{t.purchase_number ? " · سفارش " + t.purchase_number : ""} · {ticketDate(t.updated_at)}</Typography>
        </Box>
        <Chip size="small" label={ticketStatuses[t.status]} />
      </Stack>
    </Paper>)}
    {next > 0 && !error && <Button onClick={() => setOffset(next)} disabled={loading}>تیکت‌های بیشتر</Button>}
  </Stack>;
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

  return <Stack spacing={2}>
    <Box><Button component={Link} to="/support-tickets">بازگشت به تیکت‌ها</Button></Box>
    {error && <Alert severity="error" action={<Button disabled={busy || loading} onClick={() => setRefresh(v => v + 1)}>تازه‌سازی</Button>}>{error}</Alert>}
    {notice && <Alert severity="success">{notice}</Alert>}
    {loading && <Typography role="status">در حال دریافت گفت‌وگو…</Typography>}
    {ticket && <>
      <Paper variant="outlined" sx={{ p: 2, overflowWrap: "anywhere" }}>
        <Typography variant="h5" component="h1">{ticket.subject}</Typography>
        <Typography>{ticketKinds[ticket.kind]} · {ticketStatuses[ticket.status]}</Typography>
        <Typography variant="body2">شناسه تیکت <span dir="ltr">{ticket.id}</span></Typography>
        {ticket.purchase_id && <Typography><Link to={"/orders/" + encodeURIComponent(ticket.purchase_id)}>سفارش {ticket.purchase_number}</Link>{ticket.related_label ? " · " + ticket.related_label : ""}{ticket.display_related_label && <span style={{ display: "block", fontSize: "0.85em" }}>نمایش در سایت · {ticket.display_related_label}</span>}</Typography>}
        {!!ticket.cases?.length && <Stack spacing={0.5} mt={1}>
          <Typography variant="body2">پرونده‌های عملیاتی مرتبط</Typography>
          {ticket.cases.map(c => <Link key={c.id} to={"/support?case=" + encodeURIComponent(c.id)}>{c.name}</Link>)}
        </Stack>}
      </Paper>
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
        <Paper variant="outlined" sx={{ p: 2 }}>
          <Stack component="form" onSubmit={e => submit(e, "update")} direction={{ xs: "column", sm: "row" }} spacing={1.5}>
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
        </Paper>
      </>}
    </>}
  </Stack>;
}
