import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  Alert, Button, Checkbox, FormControlLabel, Switch, TextField,
} from "@mui/material";
import { ApiError, apiRequest } from "../../shared/api";
import { Status } from "../../shared/components";
import { Link } from "react-router-dom";

type KeySource = "panel" | "environment" | "missing";
type MapSettings = {
  version: number;
  enabled: boolean;
  daily_limit: number;
  ready: boolean;
  web_key_source: KeySource;
  service_key_source: KeySource;
  credentials_writable: boolean;
  web_key?: string;
  service_key?: string;
  credential_read_error?: boolean;
};
type Draft = {
  enabled: boolean;
  dailyLimit: string;
  webKey: string;
  serviceKey: string;
  clearWebKey: boolean;
  clearServiceKey: boolean;
};
const endpoint = "/backoffice/integrations/address-map";
const sourceLabels: Record<KeySource, string> = {
  panel: "ذخیره‌شده در پنل",
  environment: "از تنظیمات محیط اجرا",
  missing: "تنظیم نشده",
};
function draftFrom(settings: MapSettings): Draft {
  return {
    enabled: settings.enabled, dailyLimit: String(settings.daily_limit),
    webKey: settings.web_key ?? "", serviceKey: settings.service_key ?? "", clearWebKey: false, clearServiceKey: false,
  };
}

export function AddressMapSettingsPanel({ token }: { token: string }) {
  const [settings, setSettings] = useState<MapSettings>();
  const [draft, setDraft] = useState<Draft>();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [reload, setReload] = useState(0);
  const generation = useRef(0);
  const saving = useRef(false);
  const operation = useRef<{ body: string; key: string }>();

  useEffect(() => {
    const current = ++generation.current;
    setSettings(undefined);
    setDraft(undefined);
    setError("");
    setNotice("");
    setBusy(false);
    operation.current = undefined;
    void apiRequest<MapSettings>(endpoint, token).then((value) => {
      if (current !== generation.current) return;
      setSettings(value);
      setDraft(draftFrom(value));
    }).catch((failure) => {
      if (current === generation.current) setError((failure as Error).message);
    });
    return () => { generation.current++; };
  }, [token, reload]);

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!settings || !draft || saving.current) return;
    const input = {
      version: settings.version, enabled: draft.enabled, daily_limit: Number(draft.dailyLimit),
      web_key: !draft.clearWebKey && draft.webKey.trim() !== (settings.web_key ?? "") ? draft.webKey.trim() : "",
      service_key: !draft.clearServiceKey && draft.serviceKey.trim() !== (settings.service_key ?? "") ? draft.serviceKey.trim() : "",
      clear_web_key: draft.clearWebKey, clear_service_key: draft.clearServiceKey,
    };
    const body = JSON.stringify(input);
    if (operation.current?.body !== body) operation.current = { body, key: crypto.randomUUID() };
    const current = generation.current;
    saving.current = true;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const value = await apiRequest<MapSettings>(endpoint, token, input, operation.current.key);
      if (current !== generation.current) return;
      const updated = {
        ...value,
        web_key: draft.clearWebKey ? "" : input.web_key || settings.web_key,
        service_key: draft.clearServiceKey ? "" : input.service_key || settings.service_key,
        credential_read_error: settings.credential_read_error && !value.ready,
      };
      setSettings(updated);
      setDraft(draftFrom(updated));
      operation.current = undefined;
      setNotice("تنظیمات نقشه ذخیره شد.");
    } catch (failure) {
      if (current !== generation.current) return;
      const apiError = failure as ApiError;
      setError(apiError.code === "gateway_key_unavailable"
        ? "کلید پایدار رمزنگاری سرور برای ذخیره در دسترس نیست."
        : apiError.status === 400
          ? "سقف روزانه و کلیدها را بررسی کنید. فعال‌کردن نقشه به هر دو کلید نیاز دارد."
          : apiError.message);
    } finally {
      saving.current = false;
      if (current === generation.current) setBusy(false);
    }
  }

  return (
    <section className="work-stack" dir="rtl" aria-label="نقشهٔ نشانی مشتری">
      {error && (
        <Alert severity="error">
          {error}
          <Button size="small" disabled={busy} onClick={() => setReload((value) => value + 1)}>
            بازخوانی تنظیمات
          </Button>
        </Alert>
      )}
      {notice && <Alert severity="success">{notice}</Alert>}
      {!settings && !error && <p role="status">دریافت تنظیمات نقشه…</p>}
      {settings && draft && (
        <div className="work-editor-layout">
        <form className="work-editor-main compact-editor-stack" onSubmit={(event) => void save(event)}>
          <div><h2>نمایش نقشه در نشانی</h2>
            <p>کلید وب نشان نقشه را نمایش می‌دهد. کلید سرویس نشان برای پیشنهاد نشانی از روی مختصات استفاده می‌شود.</p>
          </div>
          {!settings.credentials_writable && (
            <Alert severity="warning">برای ذخیرهٔ کلید تازه، کلید رمزنگاری در محیط API باید تنظیم شود.</Alert>
          )}
          {settings.credential_read_error && <Alert severity="warning">کلیدهای ذخیره‌شده با کلید فعلی سرور قابل خواندن نیستند.</Alert>}
          {settings.enabled && !settings.ready && (
            <Alert severity="warning">کلیدهای نقشه در محیط فعلی در دسترس نیستند.</Alert>
          )}
          <fieldset className="gateway-settings-fieldset" disabled={busy}>
            <div className="gateway-settings-grid">
              <FormControlLabel
                className="gateway-settings-wide"
                control={<Switch disabled={busy} checked={draft.enabled} onChange={(event) => setDraft({ ...draft, enabled: event.target.checked })} />}
                label="نمایش نقشه در فرم نشانی مشتری"
              />
              <TextField
                fullWidth size="small" label="کلید وب نشان" type="text" autoComplete="off"
                disabled={busy || !settings.credentials_writable || draft.clearWebKey}
                value={draft.webKey} onChange={(event) => setDraft({ ...draft, webKey: event.target.value })}
                inputProps={{ dir: "ltr", maxLength: 512, spellCheck: false }}
                helperText={sourceLabels[settings.web_key_source] + " · ورودی خالی، مقدار قبلی را حفظ می‌کند."}
              />
              <TextField
                fullWidth size="small" label="کلید خصوصی سرویس نشان" type="text" autoComplete="off"
                disabled={busy || !settings.credentials_writable || draft.clearServiceKey}
                value={draft.serviceKey} onChange={(event) => setDraft({ ...draft, serviceKey: event.target.value })}
                inputProps={{ dir: "ltr", maxLength: 512, spellCheck: false }}
                helperText={sourceLabels[settings.service_key_source] + " · ورودی خالی، مقدار قبلی را حفظ می‌کند."}
              />
              <FormControlLabel
                control={<Checkbox disabled={busy} checked={draft.clearWebKey} onChange={(event) => setDraft({ ...draft, webKey: event.target.checked ? "" : settings.web_key ?? "", clearWebKey: event.target.checked })} />}
                label="پاک‌کردن کلید وب"
              />
              <FormControlLabel
                control={<Checkbox disabled={busy} checked={draft.clearServiceKey} onChange={(event) => setDraft({ ...draft, serviceKey: event.target.checked ? "" : settings.service_key ?? "", clearServiceKey: event.target.checked })} />}
                label="پاک‌کردن کلید سرویس"
              />
              <TextField
                fullWidth size="small" label="سقف روزانهٔ تبدیل مختصات به نشانی" type="number" required disabled={busy}
                value={draft.dailyLimit} onChange={(event) => setDraft({ ...draft, dailyLimit: event.target.value })}
                inputProps={{ dir: "ltr", min: 1, max: 100000 }}
                helperText="سقف هر پردازش API. سقف حساب را در پنل نشان تنظیم کنید."
              />
            </div>
            <Button type="submit" variant="contained" disabled={busy}>
              {busy ? "در حال ذخیره…" : "ذخیره تنظیمات نقشه"}
            </Button>
          </fieldset>
        </form>
        <aside className="work-editor-preview" aria-label="وضعیت نقشه در سایت">
          <h2>وضعیت فعلی سایت</h2>
          <dl>
            <div><dt>نقشهٔ نشانی</dt><dd><Status value={settings.enabled && settings.ready ? "active" : "pending"}
              text={!settings.enabled ? "خاموش" : settings.ready ? "آمادهٔ نمایش" : "نیازمند تنظیم کلید"}/></dd></div>
            <div><dt>سقف روزانه</dt><dd>{settings.daily_limit.toLocaleString("fa-IR")}</dd></div>
          </dl>
          <p>مشتری همیشه می‌تواند نشانی را دستی وارد کند. استان‌ها و شهرهای قابل انتخاب در بخش جغرافیا مدیریت می‌شوند.</p>
          <Button component={Link} variant="outlined" size="small" to="/commerce-settings?tab=geography">استان‌ها و شهرها</Button>
        </aside>
        </div>
      )}
    </section>
  );
}
