import { useEffect, useRef, useState, type FormEvent } from "react";
import { Alert, Button, LinearProgress, TextField } from "@mui/material";
import { ApiError, apiRequest } from "../../shared/api";
import { ChoiceField } from "../../shared/option-select";
import { SectionHelp } from "../../shared/section-help";

type Parameter = { name: string; field: string };
type Draft = { template_id: string; parameters: Parameter[] };
type Template = Draft & {
  event: string;
  label: string;
  sample: string;
  previous_text?: string;
  suggested_parameters: Parameter[];
  fields: { name: string; label: string; example: string }[];
};
type Directory = { version: number; templates: Template[] };
type SaveResult = { version: number; template: Template };
const endpoint = "/backoffice/integrations/sms/templates";
const independentEvents = new Set(["seller.order.accepted", "customer.default", "staff.supply.exception"]);
const digits = (value: string) => value.trim()
  .replace(/[۰-۹]/g, digit => String("۰۱۲۳۴۵۶۷۸۹".indexOf(digit)))
  .replace(/[٠-٩]/g, digit => String("٠١٢٣٤٥٦٧٨٩".indexOf(digit)));

export function SMSTemplatesPanel({ token }: { token: string }) {
  const [directory, setDirectory] = useState<Directory>();
  const [selected, setSelected] = useState("seller.order.accepted");
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [attempt, setAttempt] = useState(0);
  const operation = useRef<{ signature: string; key: string }>();
  useEffect(() => {
    let current = true;
    setError("");
    void apiRequest<Directory>(endpoint, token).then(result => {
      if (current) setDirectory(result);
    }).catch(error => {
      if (current) setError(error instanceof Error ? error.message : "دریافت الگوها انجام نشد.");
    });
    return () => { current = false; };
  }, [token, attempt]);

  const template = directory?.templates.find(item => item.event === selected);
  const draft = drafts[selected] ?? {
    template_id: template?.template_id ?? "",
    parameters: template?.template_id ? template.parameters : template?.suggested_parameters ?? [],
  };
  const id = digits(draft.template_id);
  const invalidID = !!id && (!/^[0-9]+$/.test(id) || Number(id) < 1 || Number(id) > 2147483647);
  const parameters = draft.parameters.map(row => ({ ...row, name: row.name.trim() }));
  const invalidParameters = !parameters.length ||
    parameters.some(row => !/^[A-Za-z0-9_]{1,40}$/.test(row.name) || !template?.fields.some(field => field.name === row.field)) ||
    new Set(parameters.map(row => row.name.toUpperCase())).size !== parameters.length;
  const changed = id !== template?.template_id || JSON.stringify(parameters) !== JSON.stringify(template?.parameters);
  const canSave = !busy && changed && !!id && !invalidID && !invalidParameters;
  const inherited = !independentEvents.has(selected);
  const hasDefault = directory?.templates.some(item => item.event === "customer.default" && !!item.template_id);

  function change(next: Draft) {
    setDrafts(previous => ({ ...previous, [selected]: next }));
    setError("");
    setNotice("");
  }

  function changeParameter(index: number, patch: Partial<Parameter>) {
    change({ ...draft, parameters: draft.parameters.map((row, i) => i === index ? { ...row, ...patch } : row) });
  }

  async function save(clear: boolean) {
    if (!template || !directory || busy || (clear ? !template.template_id : !canSave)) return;
    const input = {
      version: directory.version,
      event: selected,
      template_id: clear ? "" : id,
      parameters: clear ? [] : parameters,
    };
    const signature = JSON.stringify(input);
    if (operation.current?.signature !== signature) operation.current = { signature, key: crypto.randomUUID() };
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await apiRequest<SaveResult>(endpoint, token, input, operation.current.key);
      setDirectory({ ...directory, version: result.version, templates: directory.templates.map(item => item.event === selected ? result.template : item) });
      setDrafts(previous => {
        const next = { ...previous };
        delete next[selected];
        return next;
      });
      operation.current = undefined;
      setNotice(clear ? "اتصال این الگو حذف شد." : "اتصال الگو ذخیره شد.");
    } catch (error) {
      setError(error instanceof ApiError && error.code === "invalid_sms_template"
        ? "شناسه یا پارامترها معتبر نیستند. قالب سفارش باید شناسه‌ای جدا از قالب ورود داشته باشد."
        : error instanceof Error ? error.message : "ذخیرهٔ الگو انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    void save(false);
  }

  return <section className="work-queue" aria-label="الگوهای پیامک سفارش">
    <div className="dashboard-queue-heading">
      <div><h2>الگوهای پیامک سفارش</h2><p>قالب تأییدشدهٔ SMS.ir را به رخداد سفارش وصل کنید.</p></div>
      <SectionHelp section="sms-templates" label="راهنمای الگوی پیامک" />
    </div>
    {!directory && !error && <LinearProgress aria-label="دریافت الگوهای پیامک" />}
    <div className="work-content-body compact-editor-stack">
      {error && <Alert severity="error" action={<Button disabled={busy} onClick={() => setAttempt(n => n + 1)}>خواندن دوباره</Button>}>{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {directory && template && <form className="compact-editor-stack" onSubmit={submit}>
        <ChoiceField label="رخداد سفارش" options={directory.templates.map(item => ({ id: item.event, name: item.label }))}
          value={selected} disabled={busy} onChange={value => { setSelected(value); setError(""); setNotice(""); }} />
        {inherited && !template.template_id && <Alert severity={hasDefault ? "info" : "warning"}>{hasDefault
          ? "این رخداد اکنون از قالب عمومی مشتری استفاده می‌کند."
          : "پیام‌های این رخداد تا ثبت قالب عمومی مشتری یا قالب اختصاصی در صف می‌مانند."}</Alert>}
        {!inherited && !template.template_id && <Alert severity="info">پیام‌ها تا ثبت شناسهٔ قالب در صف می‌مانند.</Alert>}
        <div className="compact-editor-grid">
          <TextField size="small" label="شناسهٔ قالب تأییدشده" value={draft.template_id} required disabled={busy}
            inputProps={{ dir: "ltr", inputMode: "numeric", maxLength: 10 }} error={invalidID}
            helperText={invalidID ? "شناسه باید یک عدد صحیح مثبت باشد." : "شناسه را از بخش قالب‌ها در پنل SMS.ir بردارید."}
            onChange={event => change({ ...draft, template_id: event.target.value })} />
        </div>
        <section className="compact-editor-box compact-editor-stack">
          <h3>پارامترهای قالب</h3>
          <p>نام پارامتر را مطابق قالب تأییدشده و بدون علامت # وارد کنید. هر مقدار ارسالی حداکثر ۲۵ نویسه است.</p>
          {draft.parameters.map((parameter, index) => <div key={index} className="compact-editor-grid">
            <TextField size="small" label="نام پارامتر در SMS.ir" required disabled={busy} value={parameter.name}
              inputProps={{ dir: "ltr", maxLength: 40, spellCheck: false }}
              error={!!parameter.name && !/^[A-Za-z0-9_]{1,40}$/.test(parameter.name.trim())}
              onChange={event => changeParameter(index, { name: event.target.value })} />
            <ChoiceField label="مقدار از چریوا" required disabled={busy} value={parameter.field}
              helperText={template.fields.find(field => field.name === parameter.field)?.example}
              options={template.fields.map(field => ({ id: field.name, name: field.label }))}
              onChange={field => changeParameter(index, { field })} />
            <div className="work-row-actions">
              <Button size="small" disabled={busy} onClick={() => change({ ...draft, parameters: draft.parameters.filter((_, i) => i !== index) })}>حذف پارامتر</Button>
            </div>
          </div>)}
          <div className="work-row-actions">
            <Button size="small" variant="outlined" disabled={busy || draft.parameters.length >= template.fields.length}
              onClick={() => change({ ...draft, parameters: [...draft.parameters, { name: "", field: "" }] })}>افزودن پارامتر</Button>
          </div>
        </section>
        <section className="compact-editor-box">
          <h3>متن پیشنهادی برای ثبت در SMS.ir</h3>
          <p style={{ overflowWrap: "anywhere" }}>{template.sample}</p>
          {template.previous_text && <details><summary>متن ذخیره‌شده در روش قبلی</summary><p>{template.previous_text}</p></details>}
        </section>
        <div className="work-row-actions">
          <Button type="submit" variant="contained" disabled={!canSave}>{busy ? "در حال ذخیره…" : "ذخیرهٔ اتصال الگو"}</Button>
          {template.template_id && <Button variant="outlined" disabled={busy} onClick={() => void save(true)}>حذف اتصال الگو</Button>}
        </div>
      </form>}
    </div>
  </section>;
}
