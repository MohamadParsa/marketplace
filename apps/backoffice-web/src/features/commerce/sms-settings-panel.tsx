import { useEffect, useRef, useState, type FormEvent } from "react";
import { Alert, Button, LinearProgress, TextField } from "@mui/material";
import { Link } from "react-router-dom";
import { ApiError, apiRequest } from "../../shared/api";
import { SectionHelp } from "../../shared/section-help";

type SMSFields = { api_key: string; template_id: string; otp_parameter: string; transactional_line: string };
type SMSSettings = Omit<SMSFields, "api_key"> & {
  version: number;
  otp_configured: boolean;
  orders_configured: boolean;
  credentials_writable: boolean;
  from_panel: boolean;
};
type EditorSettings = SMSSettings & { api_key?: string; credential_read_error?: boolean };

const endpoint = "/backoffice/integrations/sms";
const digits = (value: string) => value.trim()
  .replace(/[۰-۹]/g, digit => String("۰۱۲۳۴۵۶۷۸۹".indexOf(digit)))
  .replace(/[٠-٩]/g, digit => String("٠١٢٣٤٥٦٧٨٩".indexOf(digit)));
const fieldsFrom = (settings: EditorSettings): SMSFields => ({
  api_key: settings.api_key ?? "",
  template_id: settings.template_id,
  otp_parameter: settings.otp_parameter || "CODE",
  transactional_line: settings.transactional_line,
});

export function SMSSettingsPanel({ token }: { token: string }) {
  const [settings, setSettings] = useState<EditorSettings>();
  const [fields, setFields] = useState<SMSFields>();
  const [busy, setBusy] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const idempotencyKey = useRef<string>();

  useEffect(() => {
    let current = true;
    setError("");
    setNotice("");
    void apiRequest<EditorSettings>(endpoint, token).then(result => {
      if (!current) return;
      setSettings(result);
      setFields(fieldsFrom(result));
      idempotencyKey.current = undefined;
    }).catch(error => {
      if (current) setError(error instanceof Error ? error.message : "دریافت تنظیمات پیامک انجام نشد.");
    });
    return () => { current = false; };
  }, [token, attempt]);

  function change(field: keyof SMSFields, value: string) {
    setFields(previous => previous && { ...previous, [field]: value });
    idempotencyKey.current = undefined;
    setNotice("");
  }

  const template = digits(fields?.template_id ?? "");
  const line = digits(fields?.transactional_line ?? "");
  const parameter = fields?.otp_parameter.trim() ?? "";
  const key = fields?.api_key.trim() ?? "";
  const activeInputs = { api_key: key, template_id: template, otp_parameter: parameter, transactional_line: line };
  const changed = !!settings && (!settings.from_panel || JSON.stringify(fieldsFrom(settings)) !== JSON.stringify(activeInputs));
  const invalidTemplate = template !== "" && (!/^[0-9]+$/.test(template) || +template < 1 || +template > 2147483647);
  const invalidParameter = parameter !== "" && !/^[A-Za-z0-9_]{1,64}$/.test(parameter);
  const invalidLine = line !== "" && (!/^[0-9]{1,19}$/.test(line) || /^0+$/.test(line) || BigInt(line) > 9223372036854775807n);
  const invalidKey = key !== "" && /\s/.test(key);
  const canSave = settings?.credentials_writable && changed && !busy && !!key && !!template && !!parameter
    && !invalidTemplate && !invalidParameter && !invalidLine && !invalidKey;

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!settings || !canSave) return;
    idempotencyKey.current ??= crypto.randomUUID();
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await apiRequest<SMSSettings>(endpoint, token, {
        ...activeInputs, api_key: key === settings.api_key ? undefined : key, version: settings.version,
      }, idempotencyKey.current);
      const next = { ...result, api_key: key };
      setSettings(next);
      setFields(fieldsFrom(next));
      idempotencyKey.current = undefined;
      setNotice("تنظیمات پیامک ذخیره شد.");
    } catch (error) {
      setError(error instanceof ApiError ? error.message : "ذخیرهٔ تنظیمات پیامک انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  return <section className="work-queue" aria-label="تنظیمات SMS.ir">
    <div className="dashboard-queue-heading">
      <div><h2>تنظیمات SMS.ir</h2><p>اتصال پیامک ورود، سفارش و تغییر وضعیت</p></div>
      <SectionHelp section="sms-settings" label="راهنمای تنظیم پیامک" />
    </div>
    {!settings && !error && <LinearProgress aria-label="دریافت تنظیمات پیامک" />}
    <div className="work-content-body compact-editor-stack">
      {error && <Alert severity="error" action={!settings && <Button onClick={() => setAttempt(n => n + 1)}>تلاش دوباره</Button>}>{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {settings && fields && <>
        {!settings.credentials_writable && <Alert severity="warning">کلید رمزگذاری سرور باید برای ذخیرهٔ امن تنظیمات فعال باشد.</Alert>}
        {settings.credential_read_error && <Alert severity="warning">کلید ذخیره‌شده قابل خواندن نیست. کلید تازهٔ SMS.ir را وارد کنید.</Alert>}
        <div className="work-row-actions">
          <span>{settings.from_panel ? "منبع تنظیمات: بک‌آفیس" : "منبع تنظیمات فعلی: محیط سرور"}</span>
          <Button size="small" variant="text" disabled={busy} onClick={() => setAttempt(n => n + 1)}>خواندن دوبارهٔ تنظیمات</Button>
        </div>
        <form className="compact-editor-stack" onSubmit={save} autoComplete="off">
          <TextField name="sms-service-key" label="کلید وب‌سرویس SMS.ir" value={fields.api_key} required
            disabled={busy || !settings.credentials_writable} inputProps={{ dir: "ltr", autoComplete: "off", maxLength: 512, spellCheck: false }}
            error={invalidKey} helperText={invalidKey ? "کلید وب‌سرویس نباید فاصله داشته باشد." : undefined}
            onChange={event => change("api_key", event.target.value)} />
          <section className="compact-editor-box compact-editor-stack">
            <h3>پیامک ورود و ثبت‌نام</h3>
            <div className="compact-editor-grid">
              <TextField label="شناسهٔ قالب OTP" value={fields.template_id} required disabled={busy || !settings.credentials_writable}
                inputProps={{ dir: "ltr", inputMode: "numeric", maxLength: 10 }} error={invalidTemplate}
                helperText={invalidTemplate ? "شناسهٔ قالب باید عدد صحیح مثبت باشد." : "شناسهٔ قالب تأییدشده در پنل SMS.ir"}
                onChange={event => change("template_id", event.target.value)} />
              <TextField label="نام پارامتر کد" value={fields.otp_parameter} required disabled={busy || !settings.credentials_writable}
                inputProps={{ dir: "ltr", maxLength: 64, spellCheck: false }} error={invalidParameter}
                helperText={invalidParameter ? "نام پارامتر باید با حروف انگلیسی، عدد یا زیرخط نوشته شود." : "همان نامی که در قالب تعریف شده است، مثل CODE"}
                onChange={event => change("otp_parameter", event.target.value)} />
            </div>
            <small>{settings.otp_configured ? "اطلاعات ورود وارد شده است." : "اطلاعات ورود ناقص است."}</small>
          </section>
          <section className="compact-editor-box compact-editor-stack">
            <h3>پیامک سفارش و اعلان‌ها</h3>
            <TextField label="سرشمارهٔ خدماتی ارسال" value={fields.transactional_line} disabled={busy || !settings.credentials_writable}
              inputProps={{ dir: "ltr", inputMode: "numeric", maxLength: 19 }} error={invalidLine}
              helperText={invalidLine ? "سرشماره را به‌صورت عدد معتبر وارد کنید." : "خط خدماتی مجاز برای ثبت سفارش، تغییر وضعیت و سایر اعلان‌ها"}
              onChange={event => change("transactional_line", event.target.value)} />
            <small>{settings.orders_configured ? "سرشمارهٔ ارسال و کلید وب‌سرویس تنظیم شده‌اند." : "سرشمارهٔ ارسال هنوز تنظیم نشده است."}</small>
          </section>
          <div className="work-row-actions">
            <Button variant="contained" type="submit" disabled={!canSave}>{busy ? "در حال ذخیره…" : "ذخیرهٔ تنظیمات پیامک"}</Button>
            <Button variant="outlined" component={Link} to="/notifications">مشاهدهٔ سابقهٔ اعلان‌ها</Button>
          </div>
        </form>
      </>}
    </div>
  </section>;
}
