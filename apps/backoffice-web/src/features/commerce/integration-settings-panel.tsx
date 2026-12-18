import { Add, ChatBubbleOutline } from "@mui/icons-material";
import { EditorTabs } from "../../shared/editor-tabs";
import { Status } from "../../shared/components";
import { WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import { GuidedFormTitle } from "../../shared/section-help";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Alert, Box, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, FormControlLabel, Stack, Switch, TextField, Typography } from "@mui/material";
import { apiRequest, ApiError } from "../../shared/api";
import { MultiChoiceField } from "../../shared/option-select";
import { baleEventOptions as options, baleEventName as eventName } from "./bale-events";

type BaleGroup = { id: string; title: string; chat_id: string; events: string[]; enabled: boolean };
type View = {
  version: number;
  bale: { backoffice_url: string; token_configured: boolean; groups: BaleGroup[] };
  credentials_writable: boolean;
  bale_token?: string;
  credential_read_error?: boolean;
};
type GroupMutation = { version: number; group: BaleGroup; removed?: boolean };

const endpoint = "/backoffice/integrations";
const newGroup = (): BaleGroup => ({ id: "", title: "", chat_id: "", events: [], enabled: false });

export function IntegrationSettingsPanel({ token }: { token: string }) {
  const [view, setView] = useState<View>();
  const [tab,setTab] = useState("groups");
  const [groupSearch,setGroupSearch] = useState("");
  const [origin, setOrigin] = useState("");
  const [secret, setSecret] = useState("");
  const [clear, setClear] = useState(false);
  const [draft, setDraft] = useState<BaleGroup>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [refresh, setRefresh] = useState(0);
  const attempt = useRef({ fingerprint: "", key: "" });

  const acceptView = useCallback((v: View) => {
    setView(v);
    setOrigin(v.bale.backoffice_url || window.location.origin);
    setSecret(v.bale_token ?? "");
    setClear(false);
  }, []);

  useEffect(() => {
    let current = true;
    setError("");
    setView(undefined);
    setSecret("");
    void apiRequest<View>(endpoint, token)
      .then(v => { if (current) acceptView(v); })
      .catch(e => { if (current) setError(e instanceof Error ? e.message : "دریافت تنظیمات بله ممکن نشد."); });
    return () => { current = false; };
  }, [token, refresh, acceptView]);

  const groups = view?.bale.groups ?? [];
  const groupEventsNotAvailable = new Set(groups.filter(g => g.id !== draft?.id).flatMap(g => g.events));
  const available = options.filter(o => !groupEventsNotAvailable.has(o.id) || draft?.events.includes(o.id));
  const anyActive = groups.some(g => g.enabled);

  function mutationKey(path: string, payload: unknown) {
    const fingerprint = path + JSON.stringify(payload);
    if (attempt.current.fingerprint !== fingerprint) attempt.current = { fingerprint, key: crypto.randomUUID() };
    return attempt.current.key;
  }

  async function saveShared(e: FormEvent) {
    e.preventDefault();
    if (!view || busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const changedToken = !clear && secret !== (view.bale_token ?? "") ? secret : "";
      const body = { version: view.version, bale: { shared: true, backoffice_url: origin, token: changedToken, clear_token: clear } };
      const saved = await apiRequest<View>(endpoint, token, body, mutationKey(endpoint, body));
      acceptView({
        ...saved, bale: { ...saved.bale, groups },
        bale_token: clear ? "" : changedToken || view.bale_token,
        credential_read_error: !clear && !changedToken && view.credential_read_error,
      });
      setNotice("تنظیمات مشترک بازو ذخیره شد.");
    } catch (e) {
      setError(e instanceof ApiError && e.status === 409
        ? "تنظیمات هم‌زمان تغییر کرده‌اند. داده‌ها را دوباره بارگذاری کنید."
        : e instanceof Error ? e.message : "ذخیرهٔ بازو ممکن نشد.");
    } finally { setBusy(false); }
  }

  async function saveGroup(e: FormEvent, remove = false) {
    e.preventDefault();
    if (!view || !draft || busy) return;
    if (remove && (!draft.id || !window.confirm("این گروه از مسیر ارسال اعلان‌ها حذف شود؟"))) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const path = endpoint + "/bale-groups";
      const body = { version: view.version, group: draft, remove };
      const saved = await apiRequest<GroupMutation>(path, token, body, mutationKey(path, body));
      const next = groups.some(g => g.id === draft.id)
        ? groups.flatMap(g => g.id === draft.id ? saved.removed ? [] : [saved.group] : [g])
        : [...groups, saved.group];
      setView({ ...view, version: saved.version, bale: { ...view.bale, groups: next } });
      setDraft(undefined);
      setNotice(saved.removed ? "گروه حذف شد و اعلان‌هایش برای گروه‌های دیگر آزاد شدند." : "گروه و مسیر اعلان‌های آن ذخیره شد.");
    } catch (e) {
      setError(e instanceof ApiError && e.status === 409
        ? "این شناسه یا یکی از اعلان‌ها در گروه دیگری ثبت شده، یا تنظیمات هم‌زمان تغییر کرده‌اند. داده‌ها را دوباره بارگذاری کنید."
        : e instanceof Error ? e.message : "ذخیرهٔ گروه ممکن نشد.");
    } finally { setBusy(false); }
  }

  const filtered = groups.filter(group=>[group.title,group.chat_id,...group.events.map(eventName)].join(" ").includes(groupSearch.trim()));
  return <>
    {error && !draft && <Alert severity="error" action={<Button disabled={busy} onClick={() => setRefresh(n => n+1)}>بارگذاری دوباره</Button>}>{error}</Alert>}
    {notice && <Alert severity="success">{notice}</Alert>}
    {!view && !error && <Typography role="status">دریافت تنظیمات…</Typography>}
    {view && <EditorTabs contained label="تنظیمات بله" value={tab} onChange={setTab} disabled={busy} panels={[
      {id:"groups",label:"گروه‌های اعلان",content:tab==="groups" && <WorkQueue title="گروه‌های اعلان بله"
        filters={<div className="work-filter-bar">
          <TextField placeholder="نام، شناسه یا رخداد گروه" inputProps={{"aria-label":"جست‌وجوی گروه بله"}} value={groupSearch} onChange={event=>setGroupSearch(event.target.value)}/>
          <Button type="button" variant="contained" startIcon={<Add/>} disabled={busy || Boolean(draft)} onClick={()=>{setDraft(newGroup());setNotice("");}}>افزودن گروه</Button>
        </div>}
        empty={!filtered.length ? groups.length ? "گروهی با این عبارت پیدا نشد." : "هنوز گروهی تعریف نشده است." : undefined}>
        {filtered.map(group=><WorkQueueRow key={group.id} icon={<ChatBubbleOutline/>} title={group.title}
          description={<><bdi>{group.chat_id}</bdi> · {group.events.length.toLocaleString("fa-IR")} اعلان
            {!!group.events.length && <details><summary>اعلان‌های اختصاص‌داده‌شده</summary>{group.events.map(eventName).join("، ")}</details>}</>}
          status={<Status value={group.enabled?"success":"inactive"} text={group.enabled?"فعال":"خاموش"}/>}
          action={<Button variant="outlined" disabled={busy || !!draft} onClick={()=>{setDraft({...group});setNotice("");}}>ویرایش گروه</Button>}/>)}
      </WorkQueue>},
      {id:"connection",label:"اتصال بازو",content:tab==="connection" && <section className="panel">
        <h2>تنظیمات مشترک بازو</h2>
        <p>بازوی متصل را به هر گروه اضافه کنید. هر رخداد می‌تواند عضو یک گروه باشد.</p>
            <Stack component="form" onSubmit={saveShared} spacing={1.5} sx={{ mt: 2, maxWidth: 720 }}>
              {!view.credentials_writable && <Alert severity="warning">کلید رمزنگاری سرور برای ذخیرهٔ توکن در دسترس نیست.</Alert>}
              <TextField fullWidth required size="small" label="آدرس اصلی بک‌آفیس" value={origin}
                onChange={e => setOrigin(e.target.value)} inputProps={{ dir: "ltr", maxLength: 2048 }} />
              {view.credential_read_error && <Alert severity="warning">توکن ذخیره‌شده با کلید فعلی سرور قابل خواندن نیست.</Alert>}
              <TextField fullWidth size="small" label="توکن بازوی بله" type="text" autoComplete="off"
                disabled={!view.credentials_writable || busy || clear} value={secret} onChange={e => setSecret(e.target.value)}
                helperText={view.bale.token_configured ? "برای حذف مقدار ذخیره‌شده، گزینهٔ حذف را انتخاب کنید." : "توکن یک بازوی مشترک برای گروه‌ها"}
                inputProps={{ dir: "ltr", maxLength: 300, spellCheck: false }} />
              {view.bale.token_configured && <FormControlLabel label="حذف توکن ذخیره‌شده"
                control={<Checkbox checked={clear} disabled={anyActive || busy} onChange={e => { setClear(e.target.checked); setSecret(e.target.checked ? "" : view.bale_token ?? ""); }} />} />}
              <Button type="submit" variant="contained" sx={{ alignSelf: "start" }} disabled={busy}>ذخیره تنظیمات بازو</Button>
            </Stack>
      </section>},
    ]}/>}
    {view && draft && <Dialog open fullWidth maxWidth="sm" onClose={() => !busy && setDraft(undefined)}>
            <form aria-label="ویرایش گروه بله" onSubmit={saveGroup}>
            <GuidedFormTitle section="bale-group">{draft.id ? "ویرایش گروه بله" : "افزودن گروه بله"}</GuidedFormTitle>
            <DialogContent className="compact-editor-stack">
            {error && <Alert severity="error">{error}</Alert>}
            <Box sx={{ display: "grid", gap: 1.5, gridTemplateColumns: { xs: "1fr", md: "repeat(2,minmax(0,1fr))" } }}>
              <TextField required fullWidth size="small" label="نام گروه" value={draft.title}
                onChange={e => setDraft({ ...draft, title: e.target.value })} inputProps={{ maxLength: 100 }} />
              <TextField required fullWidth size="small" label="شناسه عددی گروه بله" value={draft.chat_id}
                onChange={e => setDraft({ ...draft, chat_id: e.target.value })} inputProps={{ dir: "ltr", maxLength: 21, pattern: "-?[1-9][0-9]{0,19}" }} />
            </Box>
            <section className="compact-editor-box work-content-body bale-group-events">
            <h3>اعلان‌های این گروه</h3>
            <MultiChoiceField compactSummary label="انتخاب اعلان" value={draft.events} options={available}
              onChange={events => setDraft({ ...draft, events })} />
            <Typography variant="body2" color="text.secondary">
              {available.length ? "برای انتقال یک اعلان، ابتدا آن را از گروه فعلی بردارید." : "همهٔ اعلان‌ها در گروه‌های دیگر انتخاب شده‌اند."}
            </Typography>
            </section>
            <FormControlLabel label="ارسال اعلان به این گروه" control={<Switch checked={draft.enabled}
              disabled={!view.bale.token_configured || busy} onChange={e => setDraft({ ...draft, enabled: e.target.checked })} />} />
            </DialogContent>
            <DialogActions>
              <Button type="submit" variant="contained" disabled={busy || (draft.enabled && !draft.events.length)}>ذخیره گروه</Button>
              <Button type="button" disabled={busy} onClick={() => setDraft(undefined)}>انصراف</Button>
              {draft.id && <Button type="button" color="error" disabled={busy} onClick={e => void saveGroup(e, true)}>حذف گروه</Button>}
            </DialogActions>
            </form>
          </Dialog>}
  </>;
}
