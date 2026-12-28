import { Status } from "../../shared/components";
import { GuidedFormTitle } from "../../shared/section-help";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Alert, Button, Checkbox, Dialog, DialogActions, DialogContent, FormControlLabel, MenuItem, Switch, TextField } from "@mui/material";
import { EditorTabs } from "../../shared/editor-tabs";
import { MultiChoiceField } from "../../shared/option-select";
import { PaymentLogoField } from "./payment-logo-field";
import { parsePercent } from "./percent-input";
import { money } from "../../../../../packages/commerce-client/types";

type ProviderField = { key: string; label: string; kind: string; section?: string; format?: string; max_length?: number; default: string; required_for_activation: boolean; read_only: boolean; helper: string; options?: { value: string; label: string }[] };
type ProviderSection = { id: string; label: string; description: string; expanded: boolean };
type Provider = { id: string; name: string; execution_ready: boolean; fields: ProviderField[]; sections?: ProviderSection[] };
type Gateway = {
  id: string; version: number; provider: string; name: string; active: boolean;
  logo_id?: string; logo_url?: string; shipping_method_ids?: string[];
  min_toman: string; max_toman: string; all_categories: boolean; allowed_categories: string[]; excluded_categories: string[];
  markup_bps?: number;
  instructions: string; max_automatic_retries: number; allow_wallet_topup: boolean; allow_wallet_topup_withdrawal: boolean;
  online_refund_enabled?: boolean; refund_wallet_withdrawable?: boolean; supports_online_refund?: boolean;
  values: Record<string, string>; configured_credentials: string[]; execution_ready: boolean;
};
type Directory = { providers: Provider[]; items: Gateway[]; can_write: boolean; credentials_writable: boolean; can_read_credentials: boolean; can_test_digipay: boolean; can_test_torobpay: boolean };
type Draft = Gateway & { credentials: Record<string, string>; clear_credentials: string[]; retryText: string; markupText: string };
const base = import.meta.env.VITE_API_BASE_URL ?? "";
const digits = (v: string) => v.replace(/[۰-۹]/g, d => String(d.charCodeAt(0) - 1776)).replace(/[٠-٩]/g, d => String(d.charCodeAt(0) - 1632));
const isCredential = (field: ProviderField) => field.kind === "secret" || field.kind === "credential";

export function PaymentGatewaySettings({ token, categories, shipping, children }: { token: string; categories: { id: string; name: string }[]; shipping: { id:string; name:string }[]; children?: import("react").ReactNode }) {
  const [directory, setDirectory] = useState<Directory | null>(null);
  const [error, setError] = useState(""), [notice, setNotice] = useState(""), [loading, setLoading] = useState(false), [busy, setBusy] = useState(false);
  const [draft, setDraft] = useState<Draft | null>(null), [tab, setTab] = useState("general"), [fields, setFields] = useState<Record<string, string>>({});
  const [openSections, setOpenSections] = useState<Record<string, boolean>>({});
  const [storedCredentials, setStoredCredentials] = useState<Record<string, string>>({});
  const [credentialLoading, setCredentialLoading] = useState(false);
  const [credentialError, setCredentialError] = useState("");
  const [connectionCheck, setConnectionCheck] = useState<{ provider: string; connected: boolean; message: string; http_status?: number } | null>(null);
  const generation = useRef(0), saving = useRef(false), pending = useRef<{ fingerprint: string; key: string } | null>(null);
  const load = useCallback(async () => {
    const current = ++generation.current; setLoading(true); setError("");
    try {
      const response = await fetch(base + "/backoffice/commerce/gateways", { headers: { Authorization: "Bearer " + token }, cache: "no-store" });
      if (!response.ok) throw Error(response.status === 403 ? "مجوز مشاهده تنظیمات درگاه را ندارید." : "دریافت تنظیمات درگاه انجام نشد.");
      const data = await response.json() as Directory;
      if (current === generation.current) setDirectory(data);
    } catch (e) { if (current === generation.current) setError(e instanceof Error ? e.message : "دریافت تنظیمات درگاه انجام نشد."); }
    finally { if (current === generation.current) setLoading(false); }
  }, [token]);
  useEffect(() => { setDirectory(null); setDraft(null); setConnectionCheck(null); pending.current = null; void load(); return () => { generation.current++; }; }, [load]);
  const provider = directory?.providers.find(item => item.id === draft?.provider);
  const editProvider = draft?.provider;
  const editVersion = draft?.version;
  const hasSavedCredentials = !!draft?.configured_credentials.length;
  const canReadCredentials = directory?.can_read_credentials;
  useEffect(() => {
    setStoredCredentials({}); setCredentialLoading(false); setCredentialError("");
    if (!editProvider || !hasSavedCredentials || !canReadCredentials) return;
    const controller = new AbortController();
    setCredentialLoading(true);
    void (async () => {
      try {
        const response = await fetch(base + "/backoffice/commerce/gateways/" + encodeURIComponent(editProvider) + "/credentials", {
          cache: "no-store", headers: { Authorization: "Bearer " + token }, signal: controller.signal,
        });
        if (!response.ok) {
          const failure = await response.json().catch(() => null);
          throw Error(failure?.code === "gateway_key_unavailable"
            ? "اطلاعات ذخیره‌شده با کلید فعلی سرور قابل خواندن نیست."
            : "خواندن اطلاعات ذخیره‌شده ممکن نشد.");
        }
        const result = await response.json() as { version: number; credentials: Record<string, string> };
        if (result.version !== editVersion) throw Error("تنظیمات درگاه تغییر کرده است. پنجره را ببندید و فهرست را به‌روزرسانی کنید.");
        if (!controller.signal.aborted) setStoredCredentials(result.credentials);
      } catch (e) {
        if (!controller.signal.aborted) setCredentialError(e instanceof Error ? e.message : "خواندن اطلاعات ذخیره‌شده ممکن نشد.");
      } finally {
        if (!controller.signal.aborted) setCredentialLoading(false);
      }
    })();
    return () => controller.abort();
  }, [editProvider, editVersion, hasSavedCredentials, canReadCredentials, token]);
  const open = (item?: Gateway) => {
    const selected = directory?.providers.find(p => p.id === item?.provider) ?? directory?.providers[0];
    if (!selected) return;
    const values = Object.fromEntries(selected.fields.filter(f => !isCredential(f)).map(f => [f.key, f.default]));
    setDraft({ id: "", version: 0, provider: selected.id, name: selected.name, active: false, min_toman: "0", max_toman: "", all_categories: true, allowed_categories: [], excluded_categories: [], instructions: "", max_automatic_retries: 0, allow_wallet_topup: false, allow_wallet_topup_withdrawal: false, values, configured_credentials: [], execution_ready: false, ...item, credentials: {}, clear_credentials: [], retryText: String(item?.max_automatic_retries ?? 0), markupText: String((item?.markup_bps ?? 0) / 100) });
    setFields({}); setConnectionCheck(null);
    setStoredCredentials({}); setCredentialError("");
    setOpenSections(Object.fromEntries(selected.fields.filter(isCredential).map(field => [field.section ?? "", true])));
    setTab("general"); setError(""); setNotice(""); pending.current = null;
  };
  const patch = (next: Partial<Draft>) => {
    setDraft(current => current ? { ...current, ...next } : null);
    setFields({}); setError("");
  };
  const close = () => { if (!saving.current) { setDraft(null); setFields({}); pending.current = null; } };
  async function save(event: FormEvent) {
    event.preventDefault(); if (!draft || saving.current) return;
    const retry = digits(draft.retryText).trim();
    if (!/^\d+$/.test(retry) || Number(retry) > 10) { setFields({ max_automatic_retries: "تعداد تلاش مجدد باید از صفر تا ۱۰ باشد." }); setTab("general"); return; }
    const { configured_credentials: _configured, execution_ready: _ready, supports_online_refund: _refundSupported, retryText: _retryText, markupText, ...input } = draft;
    try {
      input.markup_bps = parsePercent(markupText.trim() || "0");
    } catch (reason) {
      setFields({ markup_bps: reason instanceof Error ? reason.message : "درصد مارکاپ معتبر نیست." });
      setTab("general");
      return;
    }
    input.credentials = Object.fromEntries(Object.entries(input.credentials).filter(([key, value]) => value !== (storedCredentials[key] ?? "")));
    input.max_automatic_retries = Number(retry); input.min_toman = digits(input.min_toman); input.max_toman = digits(input.max_toman);
    const fingerprint = JSON.stringify(input);
    if (pending.current?.fingerprint !== fingerprint) pending.current = { fingerprint, key: crypto.randomUUID() };
    saving.current = true; setBusy(true); setError(""); setFields({});
    const current = generation.current;
    try {
      const response = await fetch(base + "/backoffice/commerce/gateways", { method: "POST", cache: "no-store", headers: { Authorization: "Bearer " + token, "Content-Type": "application/json", "Idempotency-Key": pending.current.key }, body: fingerprint });
      const result = await response.json();
      if (current !== generation.current) return;
      if (!response.ok) {
        if (result.fields) {
          setFields(result.fields); setTab(Object.keys(result.fields).some(k => k.startsWith("values.") || k.startsWith("credentials")) ? "connection" : "general");
          setOpenSections(current => ({ ...current, ...Object.fromEntries((provider?.fields ?? []).filter(f => result.fields[(isCredential(f) ? "credentials." : "values.") + f.key]).map(f => [f.section ?? "", true])) }));
        }
        throw Error(result.code === "gateway_key_unavailable" ? "کلید نگهداری امن اطلاعات اتصال در سرور تنظیم نشده یا تغییر کرده است." : response.status === 409 ? "این تنظیمات قبلاً تغییر کرده است؛ پنجره را ببندید و فهرست را به‌روزرسانی کنید." : response.status === 403 ? "مجوز ذخیره تنظیمات درگاه را ندارید." : result.fields ? "فیلدهای مشخص‌شده را اصلاح کنید." : "ذخیره انجام نشد؛ می‌توانید همین درخواست را دوباره ارسال کنید.");
      }
      const saved = result as Gateway;
      setDirectory(data => data ? { ...data, items: data.items.map(g => g.provider === saved.provider ? saved : g) } : data);
      setDraft(null); pending.current = null; setNotice("تنظیمات درگاه ذخیره شد.");
    } catch (e) { if (current === generation.current) setError(e instanceof Error ? e.message : "ذخیره تنظیمات انجام نشد."); }
    finally { saving.current = false; setBusy(false); }
  }
  async function toggleSetting(item: Gateway, changes: Partial<Pick<Gateway, "active" | "allow_wallet_topup" | "allow_wallet_topup_withdrawal" | "values">>) {
    if (saving.current || !directory?.can_write) return;
    const { configured_credentials: _configured, execution_ready: _ready, supports_online_refund: _refundSupported, ...input } = item;
    Object.assign(input, changes);
    const fingerprint = JSON.stringify(input);
    if (pending.current?.fingerprint !== fingerprint) pending.current = { fingerprint, key: crypto.randomUUID() };
    saving.current = true; setBusy(true); setError(""); setNotice("");
    const current = generation.current;
    try {
      const response = await fetch(base + "/backoffice/commerce/gateways", { method: "POST", cache: "no-store", headers: { Authorization: "Bearer " + token, "Content-Type": "application/json", "Idempotency-Key": pending.current.key }, body: fingerprint });
      const result = await response.json();
      if (current !== generation.current) return;
      if (!response.ok) throw Error(response.status === 409 ? "تنظیمات تغییر کرده است؛ فهرست را به‌روزرسانی کنید." : result.code === "gateway_key_unavailable" ? "کلید امن اطلاعات اتصال در سرور در دسترس نیست." : "تغییر وضعیت ذخیره نشد؛ می‌توانید دوباره تلاش کنید.");
      const saved = result as Gateway;
      setDirectory(data => data ? { ...data, items: data.items.map(g => g.provider === saved.provider ? saved : g) } : data);
      pending.current = null; setNotice("تنظیمات درگاه ذخیره شد.");
    } catch (e) { if (current === generation.current) setError(e instanceof Error ? e.message : "ذخیره وضعیت انجام نشد."); }
    finally { saving.current = false; setBusy(false); }
  }
  async function checkGatewayConnection(provider: "digipay" | "torobpay") {
    if (saving.current || !(provider === "digipay" ? directory?.can_test_digipay : directory?.can_test_torobpay)) return;
    saving.current = true; setBusy(true); setConnectionCheck(null);
    const current = generation.current;
    try {
      const result = await fetch(base + "/backoffice/commerce/gateways/" + provider + "/test-connection", {
        method: "POST", cache: "no-store", headers: { Authorization: "Bearer " + token },
      });
      const data = await result.json();
      if (current !== generation.current) return;
      if (!result.ok) throw Error(data.code === "gateway_key_unavailable" ? "اطلاعات اتصال با کلید فعلی سرور قابل خواندن نیست." : "تست اتصال درگاه از بک‌آفیس انجام نشد.");
      setConnectionCheck({ ...data, provider });
    } catch (e) {
      if (current === generation.current) setConnectionCheck({ provider, connected: false, message: e instanceof Error ? e.message : "تست اتصال انجام نشد." });
    } finally { saving.current = false; setBusy(false); }
  }
  function connectionField(field: ProviderField) {
    if (!draft) return null;
    const credential = isCredential(field);
    const path = (credential ? "credentials." : "values.") + field.key;
    const configured = draft.configured_credentials.includes(field.key) && !draft.clear_credentials.includes(field.key);
    const value = credential ? draft.credentials[field.key] ?? storedCredentials[field.key] ?? "" : draft.values[field.key] ?? field.default;
    const credentialDisabled = !directory?.credentials_writable || credentialLoading || !!credentialError;
    return <div key={field.key} className={field.kind === "url" ? "gateway-settings-wide" : undefined}>
      <TextField label={field.label} select={field.kind === "select"} type="text" fullWidth size="small" value={value} error={!!fields[path]} disabled={credential && credentialDisabled} autoComplete="off" helperText={fields[path] || (credential && configured ? (canReadCredentials ? "مقدار ذخیره‌شده. برای حذف از دکمهٔ پاک‌کردن استفاده کنید." : "مقدار ذخیره شده است و فقط مدیر کل می‌تواند آن را ببیند.") : field.helper)} inputProps={{ readOnly: field.read_only, spellCheck: credential ? false : undefined, dir: credential || field.kind === "url" || field.kind === "decimal" ? "ltr" : undefined, inputMode: field.kind === "decimal" ? "decimal" : undefined, maxLength: field.max_length || 2048 }} onChange={e => {
        if (credential) { patch({ credentials: { ...draft.credentials, [field.key]: e.target.value }, clear_credentials: draft.clear_credentials.filter(k => k !== field.key) }); return; }
        const values = { ...draft.values, [field.key]: e.target.value };
        if (field.kind === "decimal") values[field.key] = digits(e.target.value).replace(/٫/g, ".");
        patch({ values });
      }}>{field.options?.map(option => <MenuItem key={option.value} value={option.value}>{option.label}</MenuItem>)}</TextField>
      {credential && configured && <Button disabled={credentialDisabled} onClick={() => patch({ credentials: { ...draft.credentials, [field.key]: "" }, clear_credentials: [...draft.clear_credentials, field.key] })}>پاک‌کردن {field.label}</Button>}
      {credential && draft.clear_credentials.includes(field.key) && <p className="gateway-field-help">این مقدار پس از ذخیره پاک می‌شود.</p>}
    </div>;
  }
  return <section className="work-queue payment-gateway-settings" aria-label="درگاه‌ها و روش‌های پرداخت" aria-busy={loading || busy}>
    <div className="dashboard-queue-heading work-row-actions"><h2>درگاه‌ها و روش‌های پرداخت</h2>
      <Button size="small" disabled={loading || busy} onClick={() => void load()}>به‌روزرسانی درگاه‌ها</Button>
    </div>
    {!draft && error && <Alert severity="error">{error}</Alert>}{notice && <Alert severity="success">{notice}</Alert>}
    {loading && !directory && <p role="status">دریافت تنظیمات درگاه‌ها…</p>}
    <div aria-label="فهرست درگاه‌های پرداخت">
    {directory?.items.map(item => <article className="work-gateway-item" key={item.provider}>
      <header className="work-gateway-row">
        <img src={base + (item.logo_url ?? "/payment-logos/" + item.provider)} alt="" width={42} height={36}/>
        <div><strong>{item.name}</strong><small>{item.shipping_method_ids?.length
          ? item.shipping_method_ids.map(id => shipping.find(method => method.id === id)?.name ?? id).join("، ")
          : "همهٔ روش‌های مجاز ارسال"}</small></div>
        <Status value={item.active ? "success" : "inactive"} text={item.active ? "فعال" : "غیرفعال"}/>
        <Button size="small" variant="outlined" disabled={loading || busy} onClick={() => open(item)}>
          {directory.can_write ? item.provider === "digipay" ? "تنظیم درگاه و طرح‌ها" : "تنظیم درگاه" : "مشاهدهٔ تنظیمات"}
        </Button>
      </header>
      <details className="work-gateway-details">
        <summary>کاربردها، سقف و گزینه‌های فعال‌سازی</summary>
      <div className="gateway-setting-summary work-service-body">
        <div><p>{directory.providers.find(p => p.id === item.provider)?.name} · {item.values.environment === "local-live" ? "پرداخت واقعی از لوکال" : item.values.environment === "production" ? "محیط واقعی" : item.provider === "digipay" ? "شبیه‌ساز محلی" : "محیط آزمایشی"}</p><p>تلاش مجدد: {item.max_automatic_retries.toLocaleString("fa-IR")} · شارژ مستقل کیف پول: {item.allow_wallet_topup ? "مجاز" : "غیرمجاز"}</p><p>حداقل: {money(item.min_toman)} · حداکثر: {item.max_toman ? money(item.max_toman) : "بدون سقف"}</p></div>
        <div className="gateway-setting-actions">
          <div className="gateway-switches">
            <FormControlLabel control={<Switch checked={item.active} disabled={!directory.can_write || loading || busy} onChange={event => void toggleSetting(item, { active: event.target.checked })} inputProps={{ "aria-label": "فعال بودن درگاه " + item.name }} />} label="فعال بودن درگاه" />
            {item.provider !== "digipay" && item.provider !== "torobpay" && item.provider !== "carbon" && <FormControlLabel control={<Switch checked={item.allow_wallet_topup} disabled={!directory.can_write || loading || busy} onChange={event => void toggleSetting(item, { allow_wallet_topup: event.target.checked })} inputProps={{ "aria-label": "امکان شارژ کیف پول با " + item.name }} />} label="امکان شارژ کیف پول" />}
            {item.allow_wallet_topup && <FormControlLabel
              control={<Switch checked={item.allow_wallet_topup_withdrawal ?? false} disabled={!directory.can_write || loading || busy}
                onChange={event => void toggleSetting(item, { allow_wallet_topup_withdrawal: event.target.checked })}
                inputProps={{ "aria-label": "امکان برداشت از شارژ " + item.name }} />}
              label="امکان برداشت از شارژ این درگاه"
            />}
          </div>
          {item.provider === "digipay" && directory.can_test_digipay && <Button variant="outlined" disabled={loading || busy}
            onClick={() => void checkGatewayConnection("digipay")}>تست اتصال API</Button>}
          {item.provider === "torobpay" && directory.can_test_torobpay && <Button variant="outlined" disabled={loading || busy}
            onClick={() => void checkGatewayConnection("torobpay")}>تست اتصال ترب‌پی</Button>}
        </div>
      </div>
      {connectionCheck?.provider === item.provider && <Alert severity={connectionCheck.connected ? "success" : "warning"}>
        {connectionCheck.message} {connectionCheck.http_status ? <bdi>HTTP {connectionCheck.http_status}</bdi> : null}
      </Alert>}
      {item.provider === "digipay" && <div className="gateway-setting-summary">
        <div>
          <strong>فعال‌سازی مستقل طرح‌ها</strong>
          <p>فقط طرح فعال و متصل به روش فروش فعال در خرید نمایش داده می‌شود. تست واقعی از لوکال فعلاً فقط برای طرح وام است.</p>
          <a href="/sales-methods">تنظیم نگاشت و مارکاپ روش فروش</a>
        </div>
        <div className="gateway-switches">
          {directory.providers.find(p => p.id === item.provider)?.fields.filter(f => f.section === "plans").map(f =>
            <FormControlLabel key={f.key} label={f.label} control={
              <Switch checked={item.values[f.key] === "true"} disabled={!directory.can_write || loading || busy}
                inputProps={{ "aria-label": "فعال بودن طرح " + f.label }}
                onChange={event => void toggleSetting(item, { values: { ...item.values, [f.key]: String(event.target.checked) } })} />
            } />)}
        </div>
      </div>}
    </details></article>)}
    {children}
    </div>
    <Dialog open={!!draft} onClose={close} fullWidth maxWidth="md" PaperProps={{ component: "form", onSubmit: (event: FormEvent) => void save(event), noValidate: true }}>
      <GuidedFormTitle section={draft?.provider === "torobpay" ? "torobpay-gateway" : draft?.provider === "carbon" ? "carbon-gateway" : "gateway-editor"}>{draft ? "تنظیمات درگاه «" + draft.name + "»" : "تنظیمات درگاه"}</GuidedFormTitle>
      <DialogContent>{draft && provider && <>
        {error && <Alert severity="error">{error}</Alert>}
        <Alert severity="info">محیط پرداخت و اطلاعات پذیرنده را پیش از فعال‌سازی بررسی کنید.</Alert>
        {draft.values.environment === "local-live" && <Alert severity="warning">این حالت به صفحهٔ رسمی درگاه می‌رود و پرداخت می‌تواند واقعی باشد. {provider.id === "zibal" ? "اگر زیبال آدرس بازگشت یا مبدأ مرورگر را نپذیرد، تست را از دامنهٔ تأییدشدهٔ پذیرنده که به نسخهٔ لوکال متصل است انجام دهید." : provider.id === "torobpay" ? "نشانی بازگشت باید HTTPS عمومیِ متصل به نسخهٔ لوکال و مجاز در پنل پذیرنده باشد." : "در صفحهٔ دیجی‌پی فقط طرح وام را انتخاب کنید."}</Alert>}
        {provider.id === "carbon" && <Alert severity="info">پیش از فعال‌سازی، دامنهٔ دقیق پرداخت، IP مجاز، فیلدهای الزامی و قرارداد تسویه را با کربن بررسی کنید.</Alert>}
        {provider.id === "torobpay" && <Alert severity="info">ترب‌پی در <a href="/sales-methods">روش فروش نقدی</a> محاسبه می‌شود. مشتری اقساط را در ترب‌پی انتخاب می‌کند.</Alert>}
        <div className="gateway-settings-fieldset">
          <EditorTabs contained label="بخش‌های تنظیمات درگاه" value={tab} onChange={setTab} disabled={busy} panels={[
            { id: "general", label: "تنظیمات عمومی", content: <fieldset disabled={busy || !directory?.can_write} className="gateway-settings-fieldset"><div className="gateway-settings-grid">
              <TextField fullWidth size="small" label="ارائه‌دهنده درگاه" value={provider.name} inputProps={{ readOnly: true }} />
              <TextField label="نام نمایشی درگاه" fullWidth size="small" required value={draft.name} error={!!fields.name} helperText={fields.name} onChange={e => patch({ name: e.target.value })} inputProps={{ maxLength: 80 }} />
              <TextField label="حداقل کل سفارش (تومان)" fullWidth size="small" value={draft.min_toman} error={!!fields.min_toman} helperText={fields.min_toman} onChange={e => patch({ min_toman: e.target.value })} inputProps={{ inputMode: "decimal" }} />
              <TextField label={provider.id === "carbon" ? "حداکثر مبلغ سفارش (تومان)" : "حداکثر (خالی = بدون سقف)"} fullWidth size="small" value={draft.max_toman} error={!!fields.max_toman} helperText={fields.max_toman} onChange={e => patch({ max_toman: e.target.value })} inputProps={{ inputMode: "decimal" }} />
              <TextField label="درصد مارکاپ درگاه" fullWidth size="small" value={draft.markupText} error={!!fields.markup_bps}
                helperText={fields.markup_bps || "روی مبلغ قابل پرداخت آنلاین، پس از مارکاپ روش فروش، تخفیف و اعتبار کیف پول. صفر یعنی بدون هزینهٔ اضافه."}
                onChange={e => patch({ markupText: e.target.value })} inputProps={{ inputMode: "decimal", maxLength: 6 }} />
              <TextField label="تلاش مجدد خودکار برای تأیید" disabled={provider.id === "carbon"} fullWidth size="small" value={draft.retryText} error={!!fields.max_automatic_retries} helperText={fields.max_automatic_retries || (provider.id === "carbon" ? "برای کربن غیرفعال است." : "صفر تا ۱۰ تلاش برای بررسی همان تراکنش. صفر یعنی خاموش.")} onChange={e => patch({ retryText: e.target.value })} inputProps={{ inputMode: "numeric", maxLength: 2 }} />
              <div className="gateway-settings-wide"><div className="gateway-switches">
                <FormControlLabel control={<Switch checked={draft.active} onChange={event => patch({ active: event.target.checked })} />} label="فعال بودن درگاه در تنظیمات" />
                {provider.id !== "digipay" && provider.id !== "torobpay" && provider.id !== "carbon" && <FormControlLabel control={<Switch checked={draft.allow_wallet_topup} onChange={event => patch({ allow_wallet_topup: event.target.checked })} />} label="امکان شارژ کیف پول" />}
                {draft.allow_wallet_topup && <FormControlLabel
                  control={<Switch checked={draft.allow_wallet_topup_withdrawal ?? false} onChange={event => patch({ allow_wallet_topup_withdrawal: event.target.checked })} />}
                  label="امکان برداشت از شارژ این درگاه"
                />}
              </div><p className="gateway-field-help">تنظیم شارژ مستقل کیف پول جدا از پرداخت سفارش است.</p></div>
              <div className="gateway-settings-wide"><div className="gateway-switches">
                {draft.supports_online_refund && <FormControlLabel control={<Switch checked={draft.online_refund_enabled ?? false} onChange={event => patch({ online_refund_enabled: event.target.checked })} />} label="فعال‌سازی استرداد آنلاین سفارش" />}
                <FormControlLabel control={<Switch checked={draft.refund_wallet_withdrawable ?? false} onChange={event => patch({ refund_wallet_withdrawable: event.target.checked })} />} label="وجه استرداد سفارش در کیف پول قابل برداشت باشد" />
              </div><p className="gateway-field-help">{draft.supports_online_refund ? "استرداد آنلاین فقط برای پرداخت واجد شرایطِ همین درگاه ارائه می‌شود." : "استرداد آنلاین برای این درگاه در دسترس نیست."} قابلیت برداشت این اعتبار از شارژ مستقیم کیف پول مستقل است.</p></div>
              <PaymentLogoField token={token} fallback={provider.id === "carbon" ? "card-transfer" : provider.id} value={draft} onChange={patch} disabled={busy || !directory?.can_write} />
              <div className="gateway-settings-wide">
                <MultiChoiceField label="روش‌های ارسال مجاز" value={draft.shipping_method_ids ?? []} options={shipping} disabled={busy || !directory?.can_write} onChange={shipping_method_ids => patch({shipping_method_ids})} />
                <p className="gateway-field-help">خالی یعنی همهٔ روش‌های ارسال. این محدودیت برای شارژ مستقل کیف پول اعمال نمی‌شود.</p>
                {fields.shipping_method_ids && <Alert severity="error">{fields.shipping_method_ids}</Alert>}
                {fields.logo_id && <Alert severity="error">{fields.logo_id}</Alert>}
              </div>
              <div className="gateway-settings-wide"><FormControlLabel control={<Checkbox checked={draft.all_categories} onChange={e => patch({ all_categories: e.target.checked })} />} label="همه دسته‌ها به جز موارد مستثنا" /></div>
              {!draft.all_categories && <MultiChoiceField label="دسته‌های مجاز" value={draft.allowed_categories} options={categories} onChange={v => patch({ allowed_categories: v })} />}
              <MultiChoiceField label="دسته‌های مستثنا" value={draft.excluded_categories} options={categories} onChange={v => patch({ excluded_categories: v })} />
              {fields.categories && <Alert severity="error" className="gateway-settings-wide">{fields.categories}</Alert>}
              <TextField className="gateway-settings-wide" label="راهنمای پرداخت" fullWidth size="small" multiline minRows={2} maxRows={4} value={draft.instructions} error={!!fields.instructions} helperText={fields.instructions} onChange={e => patch({ instructions: e.target.value })} inputProps={{ maxLength: 1000 }} />
            </div></fieldset> },
            { id: "connection", label: "اتصال درگاه", content: <fieldset disabled={busy || !directory?.can_write} className="gateway-settings-fieldset">
              {credentialLoading && <p role="status">در حال خواندن اطلاعات اتصال…</p>}
              {credentialError && <Alert severity="warning">{credentialError}</Alert>}
              {!directory?.credentials_writable && <Alert severity="warning">{directory?.can_write
                ? "کلید رمزنگاری سرور بارگذاری نشده است. برای ویرایش اطلاعات اتصال، تنظیمات راه‌اندازی سرور را بررسی کنید."
                : "برای تغییر اطلاعات اتصال، دسترسی ویرایش تنظیمات پرداخت لازم است."}</Alert>}
              {(provider.sections ?? [{ id: "", label: "مشخصات اتصال", description: "", expanded: true }]).map(section => <details className="gateway-connection-section" key={section.id} open={openSections[section.id] ?? section.expanded} onToggle={event => { const expanded = event.currentTarget.open; setOpenSections(current => current[section.id] === expanded ? current : { ...current, [section.id]: expanded }); }}>
                <summary>{section.label}</summary>{section.description && <p className="gateway-field-help">{section.description}</p>}
                <div className="gateway-settings-grid">{provider.fields.filter(f => !provider.sections || f.section === section.id).map(connectionField)}</div>
              </details>)}
            </fieldset> },
          ]} />
        </div>
      </>}</DialogContent>
      <DialogActions><Button onClick={close} disabled={busy}>بستن</Button><Button type="submit" variant="contained" disabled={busy || !directory?.can_write}>{busy ? "در حال ذخیره…" : "ذخیره تنظیمات درگاه"}</Button></DialogActions>
    </Dialog>
  </section>;
}
