import { GuidedFormTitle } from "../../shared/section-help";
import { EditorTabs } from "../../shared/editor-tabs";
import { WorkMenu, WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import { PaidOutlined, RuleOutlined, WorkspacesOutlined } from "@mui/icons-material";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { Alert, Box, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, MenuItem, Paper, Stack, Tab, Tabs, TextField, Typography } from "@mui/material";
import { SectionHelp } from "../../shared/section-help";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiRequest } from "../../shared/api";
import { PageHeader } from "../../shared/components";
import { dateTime, money, number } from "../../shared/format";
import type { GoldOfferSpec, GoldPrice } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";

type Choice = { id: string; name: string; parent_id?: string };
type Kind = "grams" | "coin";
type Mode = "choice" | "fixed" | "formula" | "inherit";
type Basis = "fixed" | "metal" | "subtotal";
type Row = { label: string; basis: Basis; bps?: number; amount_rial?: number };
type Profile = {
  id: string; version: number; name: string; category_id: string; store_id?: string;
  kind: Kind; reference_fineness?: number; rows: Row[];
};
type Rate = { key: string; amount_rial: number; version: number; expires_at: string; at: string; actor?: string; reason?: string; revoked?: boolean };
type Policy = { category_id: string; store_id?: string; mode: Mode; allow_custom: boolean };
type Impact = { offers: number; unavailable: number; products: string[] };
type Directory = {
  revision: number; rates?: Rate[]; profiles?: Profile[]; policies?: Policy[];
  can_rates: boolean; can_profiles: boolean; can_policies: boolean;
  custom_categories: Record<string, string[]>; categories: Choice[]; stores: Choice[];
  offer_policy?: Policy;
};
const coinNames: Record<string,string> = { quarter: "ربع سکه", half: "نیم سکه", full: "تمام سکه", gram: "سکهٔ گرمی" };
const modeLabels: Record<Mode,string> = {
  choice: "انتخاب با فروشنده", fixed: "فقط قیمت ثابت", formula: "فقط نرخ روز", inherit: "پیروی از دستهٔ والد",
};
const basisLabels: Record<Basis, string> = { fixed: "مبلغ ثابت هر واحد", metal: "درصد از ارزش پایه", subtotal: "درصد از جمع تا این ردیف" };
const initialProfile: Profile = { id: "", version: 0, name: "", category_id: "", kind: "grams", rows: [] };
const initialPolicy: Policy = { category_id: "", mode: "choice", allow_custom: false };

export function GoldHelp({ section = "gold-pricing" }: { section?: string }) {
  return <SectionHelp section={section} label="راهنمای قیمت‌گذاری طلا" />;
}

const digits = (value: string) => value.replace(/[۰-۹]/g, c => String("۰۱۲۳۴۵۶۷۸۹".indexOf(c)))
  .replace(/[٠-٩]/g, c => String("٠١٢٣٤٥٦٧٨٩".indexOf(c))).replace(/٫/g,".");
const decimal = (value: string, places: number) => {
  const text = digits(value.trim());
  if (!new RegExp(`^\\d+(?:\\.\\d{1,${places}})?$`).test(text)) return undefined;
  const [whole, fraction = ""] = text.split(".");
  const result = Number(whole) * 10 ** places + Number(fraction.padEnd(places, "0"));
  return Number.isSafeInteger(result) ? result : undefined;
};
const latestRates = (rates: Rate[]) => rates.filter(rate => !rates.some(other => other.key === rate.key && other.version > rate.version));
const latestProfiles = (profiles: Profile[]) => profiles.filter(profile => !profiles.some(other => other.id === profile.id && other.version > profile.version));
const rateLabel = (key: string) => key.startsWith("gram:") ?
  `هر گرم · عیار ${number(Number(key.split(":")[1]))}‰` : coinNames[key.split(":")[1]] ?? key;
const profileKey = (p: { id: string; version: number }) => `${p.id}:${p.version}`;

export function isGoldProduct(categories: Choice[], id: string) {
  const visited = new Set<string>();
  while (id && !visited.has(id)) {
    visited.add(id);
    const category = categories.find(c => c.id === id);
    if (!category) return false;
    if (category.id === "gsp-cat-884" || (category as Choice & { slug?: string }).slug === "gold") return true;
    id = category.parent_id ?? "";
  }
  return false;
}

export function useGoldOffer(product: string, store: string, enabled: boolean) {
  const { surface, authToken } = useWorkspace();
  return useQuery({
    queryKey: ["gold-pricing", surface, authToken, product, store],
    queryFn: () => apiRequest<Directory>(`/${surface}/gold-pricing?${new URLSearchParams({ product_id: product, store_id: store })}`, authToken),
    enabled: enabled && !!store,
  });
}

export function GoldOfferFields({ directory, spec, onChange, product, store, offer, disabled }: {
  directory: Directory; spec?: GoldOfferSpec; onChange: (value: GoldOfferSpec | undefined) => void;
  product: string; store: string; offer?: string; disabled?: boolean;
}) {
  const { authToken, surface } = useWorkspace();
  const policy = directory.offer_policy;
  const profiles = (directory.profiles ?? []).filter(p => !p.store_id || surface === "backoffice" || policy?.allow_custom);
  const selected = profiles.find(p => p.id === spec?.profile_id && p.version === spec?.profile_version);
  const profileValue = selected ? profileKey(selected) : "";
  const formula = spec?.profile_id !== undefined || policy?.mode === "formula";
  const [weight, setWeight] = useState(spec?.weight_mg ? String(spec.weight_mg / 1000) : "");
  const preview = useMutation({ mutationFn: () => apiRequest<GoldPrice>(`/${surface}/gold-pricing`, authToken, {
    action: "preview-offer", offer_id: offer, product_id: product, store_id: store, spec,
  }) });
  if (!policy) return null;
  const change = (next: GoldOfferSpec | undefined) => {
    preview.reset();
    onChange(next);
  };
  return <Stack gap={1.5} sx={{ my: 1 }}>
    <Stack direction="row" alignItems="center" justifyContent="space-between">
      <Typography fontWeight={700}>مدل قیمت‌گذاری طلا</Typography><GoldHelp section="gold-offer" />
    </Stack>
    <TextField select label="قیمت عرضه" value={policy.mode !== "fixed" && formula ? "formula" : "fixed"}
      disabled={disabled || policy.mode !== "choice"}
      onChange={event => change(event.target.value === "fixed" ? {} : { profile_id: "", profile_version: 0, fineness: 0 })}>
      <MenuItem value="fixed">قیمت ثابت</MenuItem><MenuItem value="formula">نرخ روز طلا یا سکه</MenuItem>
    </TextField>
    {formula && policy.mode !== "fixed" && <>
      <TextField select label="پروفایل و نسخه" value={profileValue} disabled={disabled}
        onChange={event => {
          const p = profiles.find(row => profileKey(row) === event.target.value);
          if (!p) return;
          setWeight("");
          change({ profile_id: p.id, profile_version: p.version });
        }}>
        <MenuItem value="">انتخاب کنید</MenuItem>
        {profiles.map(p => <MenuItem value={profileKey(p)} key={profileKey(p)}>
          {p.name} · نسخه {number(p.version)}{p.store_id ? " · فروشگاه" : " · الگوی ادمین"}
        </MenuItem>)}
      </TextField>
      {!profiles.length && <Alert severity="warning">برای دستهٔ این محصول هنوز پروفایلی قابل انتخاب نیست.</Alert>}
      {selected && spec && (selected.kind === "grams" ? <Box className="commerce-grid">
        <TextField label="وزن خالص طلا (گرم)" value={weight} disabled={disabled}
          onChange={event => {
            setWeight(event.target.value);
            change({ ...spec, weight_mg: decimal(event.target.value, 3) });
          }}
          helperText="مثلاً ۵۰ سوت را ۰٫۰۵ گرم وارد کنید." />
        <TextField label="عیار" value={spec.fineness || ""} disabled={disabled}
          onChange={event => change({ ...spec, fineness: Number(digits(event.target.value)) || undefined })}
          helperText="مثلاً ۱۸ یا ۷۵۰" />
      </Box> : <TextField select label="نوع سکه" value={spec.coin ?? ""} disabled={disabled}
        onChange={event => change({ ...spec, coin: event.target.value })}>
        <MenuItem value="">انتخاب کنید</MenuItem>
        {Object.entries(coinNames).map(([id,name]) => <MenuItem value={id} key={id}>{name}</MenuItem>)}
      </TextField>)}
      <Button type="button" variant="outlined" disabled={!selected || disabled || preview.isPending} onClick={() => preview.mutate()}>
        پیش‌نمایش قیمت هر واحد
      </Button>
      {preview.error && <Alert severity="error">{preview.error.message}</Alert>}
      {preview.data && <Paper variant="outlined" sx={{ p: 2 }}>
        <Typography fontWeight={700}>پروفایل اعمال‌شده: {selected?.name} · نسخه {number(selected?.version ?? 0)}</Typography>
        <Typography>ارزش پایه: {money(preview.data.base_rial)}</Typography>
        {preview.data.parts.map((row, i) => <Typography key={i}>{row.label} · {basisLabels[row.basis as Basis]}: {money(row.amount_rial)}</Typography>)}
        <Typography fontWeight={700}>قیمت نقدی هر واحد: {money(preview.data.total_rial)}</Typography>
      </Paper>}
    </>}
    {policy.mode !== "choice" && <Typography variant="caption">سیاست مؤثر: {modeLabels[policy.mode]}</Typography>}
  </Stack>;
}

export function GoldPricingPage() {
  const { surface, authToken } = useWorkspace();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const selectedTab = params.get("tab");
  const tab = selectedTab === "rates" || (selectedTab === "policies" && surface === "backoffice") ? selectedTab : "profiles";
  const [notice, setNotice] = useState("");
  const endpoint = `/${surface}/gold-pricing`;
  const query = useQuery({
    queryKey: ["gold-pricing", surface, authToken],
    queryFn: () => apiRequest<Directory>(endpoint, authToken),
  });
  const mutation = useMutation({
    mutationFn: (command: Record<string,unknown>) =>
      apiRequest<unknown>(endpoint, authToken, { revision: query.data?.revision ?? 0, ...command }),
    onSuccess: async () => {
      await Promise.all([cache.invalidateQueries({ queryKey: ["gold-pricing"] }), cache.invalidateQueries({ queryKey: ["product"] })]);
      setNotice("تغییر ثبت شد.");
    },
  });
  const save = async (command: Record<string,unknown>) => {
    setNotice("");
    return mutation.mutateAsync(command).then(() => true).catch(() => false);
  };
  const directory = query.data;
  const selectTab = (value: string) => {
    const next = new URLSearchParams(params);
    if (value === "profiles") next.delete("tab");
    else next.set("tab", value);
    setParams(next);
    mutation.reset();
    setNotice("");
  };
  return <>
    <PageHeader title="قیمت‌گذاری طلا" description={surface === "seller" ? "الگوها، پروفایل‌های فروشگاه و نرخ‌های قابل استفاده" : "نرخ پایه، الگوهای نسخه‌دار و سیاست دسته و فروشگاه"} action={<GoldHelp section={tab === "rates" ? "gold-rates" : tab === "policies" ? "gold-policies" : "gold-profiles"} />} />
    {query.isLoading && <Typography role="status">در حال بارگیری تنظیمات…</Typography>}
    {query.error && <Alert severity="error">{query.error.message}</Alert>}
    {mutation.error && <Alert severity="error">{mutation.error.message}</Alert>}
    {notice && <Alert severity="success">{notice}</Alert>}
    {directory && <EditorTabs contained label="ابزارهای قیمت‌گذاری طلا" value={tab}
      onChange={selectTab} panels={[
      {id:"profiles",label:"پروفایل‌های قیمت",content:tab==="profiles" && <>
        <ProfilesPanel data={directory} save={save} busy={mutation.isPending} saveError={mutation.error?.message} clearSaveError={mutation.reset}/>
        <WorkQueue title="نرخ‌ها و سیاست قیمت">
          <WorkQueueRow icon={<PaidOutlined/>} title="نرخ پایه" description="نرخ هر گرم و هر سکه را با زمان اعتبار ببینید."
            action={<Button variant="outlined" size="small" onClick={()=>selectTab("rates")}>مشاهدهٔ نرخ‌ها</Button>}/>
          {surface === "backoffice" && <WorkQueueRow icon={<RuleOutlined/>} title="سیاست فروشگاه و دسته"
            description="روش قیمت‌گذاری مجاز را برای دسته یا فروشگاه تعیین کنید."
            action={<Button variant="outlined" size="small" onClick={()=>selectTab("policies")}>مشاهدهٔ سیاست‌ها</Button>}/>}
        </WorkQueue>
      </>},
      {id:"rates",label:"نرخ پایه",content:tab==="rates" && <RatesPanel data={directory} save={save} busy={mutation.isPending}/>},
      ...(surface==="backoffice" ? [{id:"policies",label:"سیاست فروشگاه و دسته",content:tab==="policies" && <PoliciesPanel data={directory} save={save} busy={mutation.isPending} endpoint={endpoint}/>}] : []),
    ]}/>}
  </>;
}

type PanelProps = { data: Directory; save: (command: Record<string,unknown>) => Promise<boolean>; busy: boolean };

function RatesPanel({ data, save, busy }: PanelProps) {
  const [kind, setKind] = useState<Kind>("grams");
  const [fineness, setFineness] = useState("۱۸");
  const [coin, setCoin] = useState("quarter");
  const [toman, setToman] = useState("");
  const [reason, setReason] = useState("");
  const [expires, setExpires] = useState("");
  const key = kind === "coin" ? `coin:${coin}` : `gram:${Number(digits(fineness)) <= 24 ? Math.round(Number(digits(fineness)) * 1000 / 24) : Number(digits(fineness))}`;
  const rates = data.rates ?? [];
  const selected = latestRates(rates).find(r => r.key === key);
  const submit = (action: string) => save({
    action,
    rate: { kind, fineness: kind === "grams" ? Number(digits(fineness)) : undefined,
      coin: kind === "coin" ? coin : undefined, toman: digits(toman), reason,
      expires_at: expires || undefined },
  });
  const ratesHeading = data.can_rates ? "آخرین نرخ هر نوع" : "نرخ‌های معتبر";
  return <div className={data.can_rates ? "work-editor-layout work-content-body gold-policy-layout" : "work-content-body"}>
    {data.can_rates && <section className="work-editor-main" aria-label="ثبت نرخ پایهٔ طلا">
      <h2>ثبت نرخ دستی</h2>
      <p>با خالی گذاشتن پایان اعتبار، نرخ تا نیمه‌شب تهران معتبر است.</p>
      <Box className="compact-editor-grid">
        <TextField select label="واحد نرخ" value={kind} onChange={e => setKind(e.target.value as Kind)}>
          <MenuItem value="grams">هر گرم بر اساس عیار</MenuItem><MenuItem value="coin">هر عدد سکه</MenuItem>
        </TextField>
        {kind === "grams" ? <TextField label="عیار" value={fineness} onChange={e => setFineness(e.target.value)} helperText="نمونه ۱۸ یا ۷۵۰" /> :
          <TextField select label="نوع سکه" value={coin} onChange={e => setCoin(e.target.value)}>
            {Object.entries(coinNames).map(([id,name]) => <MenuItem value={id} key={id}>{name}</MenuItem>)}
          </TextField>}
        <TextField label="نرخ (تومان)" value={toman} onChange={e => setToman(e.target.value)} />
        <PersianDateField label="پایان اعتبار به وقت تهران" dateTime value={expires} onChange={setExpires} disabled={busy} />
        <TextField label="دلیل ثبت، اصلاح یا لغو" value={reason} onChange={e => setReason(e.target.value)} />
      </Box>
      <Stack direction="row" gap={1} flexWrap="wrap">
        <Button variant="contained" disabled={busy || !toman || !reason.trim() || Boolean(expires && !Number.isFinite(Date.parse(expires)))} onClick={() => void submit("publish-rate")}>انتشار نرخ دستی</Button>
        <Button color="error" disabled={busy || !selected || selected.revoked || !reason.trim()} onClick={() => void submit("revoke-rate")}>لغو آخرین نرخ این نوع</Button>
      </Stack>
    </section>}
    <WorkQueue title={ratesHeading} navigation={<div className="dashboard-queue-heading"><h2>{ratesHeading}</h2></div>}
      empty={!rates.length ? "هنوز نرخ پایه‌ای برای نمایش وجود ندارد." : undefined}
      footer={data.can_rates && !!rates.length && <details>
        <summary>تاریخچهٔ نرخ‌ها</summary>
        <ul>{[...rates].reverse().map(rate => <li key={rate.key + rate.version}>
          {rateLabel(rate.key)} · نسخه {number(rate.version)} · {rate.revoked ? "لغو" : money(rate.amount_rial)}
          {" · "}{dateTime(rate.at)}{" · "}{rate.reason}{" · ثبت‌کننده "}{rate.actor}
        </li>)}</ul>
      </details>}>
      {latestRates(rates).map(rate => <WorkQueueRow key={rate.key} icon={<PaidOutlined/>} title={rateLabel(rate.key)}
        description={rate.revoked ? "نسخهٔ " + number(rate.version) : "نسخهٔ " + number(rate.version) + " · تا " + dateTime(rate.expires_at)}
        status={<Chip size="small" color={rate.revoked || Date.parse(rate.expires_at) <= Date.now() ? "warning" : "default"}
          label={rate.revoked ? "لغوشده" : Date.parse(rate.expires_at) <= Date.now() ? "منقضی‌شده" : "معتبر"}/>}
        action={!rate.revoked && <strong>{money(rate.amount_rial)}</strong>}/>)}
    </WorkQueue>
  </div>;
}

function ProfilesPanel({ data, save, busy, saveError, clearSaveError }: PanelProps & { saveError?: string; clearSaveError: () => void }) {
  const { surface } = useWorkspace();
  const admin = surface === "backoffice";
  const [draft, setDraft] = useState<Profile>();
  const [inspected, setInspected] = useState<Profile>();
  const [error, setError] = useState("");
  const available = data.categories.filter(c => admin || data.custom_categories[draft?.store_id ?? ""]?.includes(c.id));
  const stores = data.stores.filter(s => admin || data.custom_categories[s.id]?.length);
  const editable = admin ? data.can_profiles : stores.length > 0;
  const versions = (data.profiles ?? []).map(profile => ({ ...profile, rows: profile.rows ?? [] }));
  const profiles = latestProfiles(versions);
  return <Stack gap={2}>
    <WorkQueue title="پروفایل‌ها و الگوهای قیمت"
      actions={<div className="work-filter-bar">{editable && <Button variant="contained" sx={{ alignSelf: "start" }} onClick={() => {
      setError("");
      clearSaveError();
      setDraft({ ...initialProfile, store_id: admin ? undefined : stores[0]?.id });
    }}>پروفایل جدید</Button>}
</div>}
      empty={!profiles.length ? "هنوز پروفایلی برای نمایش وجود ندارد." : undefined}>
      {profiles.map(p => <WorkQueueRow key={p.id} icon={<WorkspacesOutlined/>} title={p.name}
        description={[(p.kind==="grams"?"وزن و عیار":"نرخ مستقل سکه"),"نسخهٔ "+ number(p.version),data.categories.find(c => c.id===p.category_id)?.name].filter(Boolean).join(" · ")}
        status={<Chip label={p.store_id ? data.stores.find(s=>s.id===p.store_id)?.name ?? "اختصاصی" : "الگوی ادمین"} size="small"/>}

        action={<div className="work-row-actions">

          {(admin ? data.can_profiles : p.store_id && data.custom_categories[p.store_id]?.includes(p.category_id)) ?
            <Button size="small" variant="outlined" onClick={() => {setError("");clearSaveError();setDraft(p);}}>ویرایش پروفایل</Button> :
            <Button size="small" variant="outlined" onClick={() => setInspected(p)}>جزئیات پروفایل</Button>}
          <WorkMenu label={"سایر عملیات " + p.name} items={[
            ...(admin ? data.can_profiles : Boolean(p.store_id && data.custom_categories[p.store_id]?.includes(p.category_id)))
              ? [{label:"جزئیات پروفایل",run:()=>setInspected(p)}] : [],
            ...(editable && !p.store_id && (admin || stores.some(s => data.custom_categories[s.id]?.includes(p.category_id))) ? [
              {label:"ساخت کپی",run:()=>{setError("");clearSaveError();setDraft({...p,id:"",version:0,name:p.name+" (کپی)",
                store_id:admin ? undefined : stores.find(s => data.custom_categories[s.id]?.includes(p.category_id))?.id});}},
            ] : []),
          ]}/>
        </div>}/>)}
    </WorkQueue>
    {inspected && <Dialog open fullWidth maxWidth="sm" onClose={() => setInspected(undefined)}>
      <GuidedFormTitle section="gold-profiles">جزئیات پروفایل</GuidedFormTitle>
      <DialogContent><Stack gap={1}>
        <TextField select label="نسخهٔ پروفایل" value={profileKey(inspected)} onChange={event => {
          const profile = versions.find(row => profileKey(row) === event.target.value);
          if (profile) setInspected(profile);
        }}>
          {versions.filter(row => row.id === inspected.id).map(row => <MenuItem key={profileKey(row)} value={profileKey(row)}>نسخه {number(row.version)}</MenuItem>)}
        </TextField>
        <Typography>{inspected.name} · {data.categories.find(c => c.id === inspected.category_id)?.name}</Typography>
        <Typography>{inspected.kind === "grams" ? "وزن و عیار" : "نرخ مستقل هر سکه"}{inspected.reference_fineness ? " · عیار مرجع " + number(inspected.reference_fineness) : ""}</Typography>
        {inspected.rows.map((row, i) => <Typography key={i}>{number(i + 1)}. {row.label} · {basisLabels[row.basis]} · {row.basis === "fixed" ? money(row.amount_rial ?? 0) : number((row.bps ?? 0) / 100) + "٪"}</Typography>)}
        {!inspected.rows.length && <Typography>قیمت برابر ارزش پایه است.</Typography>}
      </Stack></DialogContent>
      <DialogActions><Button onClick={() => setInspected(undefined)}>بستن</Button></DialogActions>
    </Dialog>}
    {draft && <Dialog open fullWidth maxWidth="lg" onClose={() => { if (!busy) setDraft(undefined); }}>
      <DialogTitle><Stack direction="row" alignItems="center" justifyContent="space-between" gap={1}>
        {draft.id ? "ویرایش پروفایل" : "پروفایل جدید"}<GoldHelp section="gold-profiles" />
      </Stack></DialogTitle>
      <DialogContent><div className="work-editor-layout"><section className="work-editor-main"><Stack gap={1.5}>
      {draft.id && <Alert severity="info">در حال ویرایش نسخهٔ {number(draft.version)} هستید. ذخیره، نسخهٔ {number(draft.version + 1)} را می‌سازد. عرضه‌های فعلی تا انتخاب نسخهٔ تازه، فرمول قبلی خود را دارند.</Alert>}
      {(error || saveError) && <Alert severity="error">{error || saveError}</Alert>}
      <Box className="commerce-grid">
        <TextField label="نام پروفایل" value={draft.name} onChange={e => setDraft({ ...draft, name: e.target.value })} />
        <TextField select label="فروشگاه یا الگوی مشترک" value={draft.store_id ?? ""} disabled={!!draft.id}
          onChange={e => setDraft({ ...draft, store_id: e.target.value || undefined, category_id: "" })}>
          {admin && <MenuItem value="">الگوی مشترک</MenuItem>}
          {stores.map(s => <MenuItem key={s.id} value={s.id}>{s.name}</MenuItem>)}
        </TextField>
        <TextField select label="دسته‌بندی" value={draft.category_id} disabled={busy}
          onChange={e => setDraft({ ...draft, category_id: e.target.value,
            ...(e.target.value === "official-gold-coins" ? { kind: "coin", reference_fineness: undefined } : {}) })}>
          <MenuItem value="">انتخاب کنید</MenuItem>
          {available.map(c => <MenuItem key={c.id} value={c.id}>{c.name}</MenuItem>)}
        </TextField>
        <TextField select label="مبنای محاسبه" value={draft.kind} disabled={busy || draft.category_id === "official-gold-coins"}
          onChange={e => setDraft({ ...draft, kind: e.target.value as Kind, reference_fineness: undefined })}>
          <MenuItem value="grams">وزن و عیار</MenuItem><MenuItem value="coin">نرخ مستقل هر سکه</MenuItem>
        </TextField>
        {draft.kind === "grams" && <TextField label="عیار مرجع تبدیل (اختیاری)" value={draft.reference_fineness || ""}
          onChange={e => setDraft({ ...draft, reference_fineness: Number(digits(e.target.value)) || undefined })}
          helperText="فقط در صورت نبود نرخ مستقیمِ عیار محصول استفاده می‌شود." />}
      </Box>
      <Typography fontWeight={700}>ردیف‌های فرمول به ترتیب محاسبه</Typography>
      {draft.rows.map((row,i) => {
        const update = (changed: Row) => setDraft({ ...draft, rows: draft.rows.map((v, j) => i === j ? changed : v) });
        const move = (offset: number) => {
          const next = [...draft.rows];
          [next[i], next[i + offset]] = [next[i + offset], next[i]];
          setDraft({ ...draft, rows: next });
        };
        return <Paper variant="outlined" sx={{ p: 1.5 }} key={i}><Stack gap={1}>
          <Box className="commerce-grid">
            <TextField label="عنوان ردیف" value={row.label} onChange={e => update({ ...row, label: e.target.value })} />
            <TextField select label="مبنای ردیف" value={row.basis} onChange={e => update({ label: row.label, basis: e.target.value as Basis })}>
              {Object.entries(basisLabels).map(([id,label]) => <MenuItem key={id} value={id}>{label}</MenuItem>)}
            </TextField>
            <TextField label={row.basis === "fixed" ? "مبلغ (تومان)" : "درصد"} type="number"
              value={row.basis === "fixed" ? (row.amount_rial ?? 0) / 10 : (row.bps ?? 0) / 100}
              inputProps={{ step: row.basis === "fixed" ? 0.1 : 0.01, min: 0 }}
              onChange={e => update(row.basis === "fixed" ?
                { ...row, amount_rial: Math.round(Number(e.target.value) * 10) } :
                { ...row, bps: Math.round(Number(e.target.value) * 100) })} />
          </Box>
          <Stack direction="row" gap={1} flexWrap="wrap">
            <Button disabled={i === 0} onClick={() => move(-1)}>بالاتر</Button>
            <Button disabled={i === draft.rows.length - 1} onClick={() => move(1)}>پایین‌تر</Button>
            <Button color="error" onClick={() => setDraft({ ...draft, rows: draft.rows.filter((_,j) => j !== i) })}>حذف ردیف</Button>
          </Stack>
        </Stack></Paper>;
      })}
      <Stack direction="row" flexWrap="wrap" gap={1}>
        <Button disabled={busy || draft.rows.length >= 20} onClick={() => setDraft({ ...draft, rows: [...draft.rows, { label: "", basis: "fixed" }] })}>افزودن ردیف</Button>
      </Stack>

      </Stack></section>
      <aside className="work-editor-preview" aria-label="خلاصهٔ پروفایل قیمت">
        <h2>خلاصهٔ پروفایل</h2>
        <dl><div><dt>دسته</dt><dd>{available.find(c => c.id === draft.category_id)?.name || "انتخاب نشده"}</dd></div>
          <div><dt>مبنای قیمت</dt><dd>{draft.kind === "grams" ? "وزن و عیار" : "نرخ مستقل سکه"}</dd></div>
          <div><dt>تعداد اجزای فرمول</dt><dd>{number(draft.rows.length)}</dd></div>
        </dl>
        <p>{draft.kind === "grams" ? "مثال: برای پارسیان ۱۸ عیار، ابتدا وزن ضربدر نرخ طلای هم‌عیار محاسبه می‌شود." : "مثال: ارزش پایهٔ یک ربع‌سکه از نرخ همان نوع سکه خوانده می‌شود."}</p>
      </aside></div></DialogContent>

      <DialogActions>
        <Button variant="contained" disabled={busy} onClick={() => {
          if (!draft.name.trim() || !draft.category_id || draft.rows.some(row => !row.label.trim())) {
            setError("نام، دسته و عنوان ردیف‌ها را کامل کنید.");
            return;
          }
          void save({ action: "save-profile", profile: draft }).then(ok => { if (ok) setDraft(undefined); });
        }}>{draft.id ? "ذخیرهٔ نسخهٔ جدید" : "ذخیرهٔ پروفایل"}</Button>
        <Button disabled={busy} onClick={() => setDraft(undefined)}>انصراف</Button>
      </DialogActions>
    </Dialog>}
  </Stack>;
}

function PoliciesPanel({ data, save, busy, endpoint }: PanelProps & { endpoint: string }) {
  const { authToken } = useWorkspace();
  const [policy, setPolicy] = useState(initialPolicy);
  const preview = useMutation({ mutationFn: () => apiRequest<Impact>(endpoint, authToken, { action: "preview-policy", policy }) });
  const update = (next: Policy) => { preview.reset(); setPolicy(next); };
  return <div className="work-content-body work-stack">
    <WorkQueue title="سیاست‌های ثبت‌شده" navigation={<div className="dashboard-queue-heading"><h2>سیاست‌های ثبت‌شده</h2></div>}
      empty={!data.policies?.length ? "سیاست اختصاصی ثبت نشده است. انتخاب مدل با فروشنده است." : undefined}>
      {(data.policies ?? []).map(p => <WorkQueueRow key={p.category_id + ":" + p.store_id} icon={<RuleOutlined/>}
        title={data.categories.find(c => c.id === p.category_id)?.name || "دستهٔ ثبت‌شده"}
        description={(data.stores.find(s => s.id === p.store_id)?.name ?? "همهٔ فروشگاه‌ها") + " · " + modeLabels[p.mode] + (p.allow_custom ? " · پروفایل اختصاصی مجاز" : "")}
        action={data.can_policies && <Button variant="outlined" size="small" onClick={() => update(p)}>ویرایش</Button>}/>)}
    </WorkQueue>
    {data.can_policies && <div className="work-editor-layout gold-policy-layout">
      <section className="work-editor-main" aria-label="تنظیم سیاست">
      <h2>دامنه و مدل قیمت‌گذاری</h2>
      <Box className="compact-editor-grid">
        <TextField select label="دسته‌بندی" value={policy.category_id} onChange={e => update({ ...policy, category_id: e.target.value })}>
          <MenuItem value="">انتخاب کنید</MenuItem>
          {data.categories.map(c => <MenuItem key={c.id} value={c.id}>{c.name}</MenuItem>)}
        </TextField>
        <TextField select label="دامنهٔ فروشگاه" value={policy.store_id ?? ""} onChange={e => update({ ...policy, store_id: e.target.value || undefined })}>
          <MenuItem value="">همهٔ فروشگاه‌ها</MenuItem>
          {data.stores.map(s => <MenuItem key={s.id} value={s.id}>{s.name}</MenuItem>)}
        </TextField>
        <TextField select label="مدل مجاز" value={policy.mode} onChange={e => update({ ...policy, mode: e.target.value as Mode })}>
          {Object.entries(modeLabels).map(([id,label]) => <MenuItem key={id} value={id}>{label}</MenuItem>)}
        </TextField>
      </Box>
      <FormControlLabel label="اجازهٔ ساخت یا کپی پروفایل برای نقش فروشگاهی دارای مجوز" control={<Checkbox
        checked={policy.allow_custom} disabled={policy.mode === "fixed" || policy.mode === "inherit"}
        onChange={e => update({ ...policy, allow_custom: e.target.checked })} />} />
      <Stack direction="row" gap={1} flexWrap="wrap">
        <Button variant="outlined" disabled={!policy.category_id || preview.isPending} onClick={() => preview.mutate()}>پیش‌نمایش اثر سیاست</Button>
        <Button variant="contained" disabled={!preview.data || busy} onClick={() => void save({ action: "save-policy", policy })}>اعمال سیاست</Button>
      </Stack>
      </section>
      <aside className="work-editor-preview" aria-label="اثر سیاست">
      <h2>اثر سیاست</h2>
      {!preview.data && !preview.error && <p>پس از انتخاب دسته و فروشگاه، «پیش‌نمایش اثر سیاست» را بزنید.</p>}
      {preview.error && <Alert severity="error">{preview.error.message}</Alert>}
      {preview.data && <Alert severity={preview.data.unavailable ? "warning" : "info"}>
        {number(preview.data.offers)} عرضه تحت تأثیر است و {number(preview.data.unavailable)} عرضه با این سیاست بدون قیمت قابل خرید می‌شود.
        {!!preview.data.products.length && <ul>{preview.data.products.map(p => <li key={p}>{p}</li>)}</ul>}
      </Alert>}
      </aside>
    </div>}
  </div>;
}
