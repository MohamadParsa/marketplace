import { useEffect, useRef, useState, type FormEvent } from "react";
import { AddOutlined } from "@mui/icons-material";
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, LinearProgress, TextField } from "@mui/material";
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
type DialogMode = "new" | "edit" | "delete";
const endpoint = "/backoffice/integrations/sms/templates";
const independentEvents = new Set(["seller.order.accepted", "customer.default", "staff.supply.exception"]);
const digits = (value: string) => value.trim()
  .replace(/[۰-۹]/g, digit => String("۰۱۲۳۴۵۶۷۸۹".indexOf(digit)))
  .replace(/[٠-٩]/g, digit => String("٠١٢٣٤٥٦٧٨٩".indexOf(digit)));

export function SMSTemplatesPanel({ token }: { token: string }) {
  const [directory, setDirectory] = useState<Directory>();
  const [dialog, setDialog] = useState<DialogMode>();
  const [selected, setSelected] = useState("");
  const [draft, setDraft] = useState<Draft>({ template_id: "", parameters: [] });
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [attempt, setAttempt] = useState(0);
  const operation = useRef<{ signature: string; key: string }>();

  useEffect(() => {
    let current = true;
    setLoadError("");
    void apiRequest<Directory>(endpoint, token).then(result => {
      if (current) setDirectory(result);
    }).catch(problem => {
      if (current) setLoadError(problem instanceof Error ? problem.message : "دریافت الگوها انجام نشد.");
    });
    return () => { current = false; };
  }, [token, attempt]);

  const configured = directory?.templates.filter(item => item.template_id) ?? [];
  const available = directory?.templates.filter(item => !item.template_id) ?? [];
  const template = directory?.templates.find(item => item.event === selected);
  const id = digits(draft.template_id);
  const invalidID = !!id && (!/^[0-9]+$/.test(id) || Number(id) < 1 || Number(id) > 2147483647);
  const parameters = draft.parameters.map(row => ({ ...row, name: row.name.trim() }));
  const invalidParameters = !parameters.length ||
    parameters.some(row => !/^[A-Za-z0-9_]{1,40}$/.test(row.name) || !template?.fields.some(field => field.name === row.field)) ||
    new Set(parameters.map(row => row.name.toUpperCase())).size !== parameters.length;
  const changed = id !== template?.template_id || JSON.stringify(parameters) !== JSON.stringify(template?.parameters);
  const canSave = !!template && !busy && changed && !!id && !invalidID && !invalidParameters;
  const hasDefault = configured.some(item => item.event === "customer.default");

  function select(event: string) {
    const next = directory?.templates.find(item => item.event === event);
    setSelected(event);
    setDraft({ template_id: next?.template_id ?? "", parameters: next?.template_id ? next.parameters : next?.suggested_parameters ?? [] });
    setError("");
  }

  function open(mode: DialogMode, item?: Template) {
    select(item?.event ?? "");
    setNotice("");
    setDialog(mode);
    operation.current = undefined;
  }

  function close() {
    if (busy) return;
    setDialog(undefined);
    setError("");
  }

  function changeParameter(index: number, patch: Partial<Parameter>) {
    setDraft({ ...draft, parameters: draft.parameters.map((row, i) => i === index ? { ...row, ...patch } : row) });
    setError("");
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    const removing = dialog === "delete";
    if (!template || !directory || busy || (removing ? !template.template_id : !canSave)) return;
    const input = {
      version: directory.version,
      event: template.event,
      template_id: removing ? "" : id,
      parameters: removing ? [] : parameters,
    };
    const signature = JSON.stringify(input);
    if (operation.current?.signature !== signature) operation.current = { signature, key: crypto.randomUUID() };
    setBusy(true);
    setError("");
    try {
      const result = await apiRequest<SaveResult>(endpoint, token, input, operation.current.key);
      setDirectory({ ...directory, version: result.version, templates: directory.templates.map(item => item.event === selected ? result.template : item) });
      operation.current = undefined;
      setDialog(undefined);
      setNotice(removing ? "اتصال این الگو حذف شد." : "اتصال الگو ذخیره شد.");
    } catch (problem) {
      setError(problem instanceof ApiError && problem.code === "invalid_sms_template"
        ? "شناسه یا پارامترها معتبر نیستند. قالب سفارش باید شناسه‌ای جدا از قالب ورود داشته باشد."
        : problem instanceof Error ? problem.message : "ذخیرهٔ الگو انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  return <section className="work-queue" aria-label="الگوهای پیامک سفارش">
    <div className="dashboard-queue-heading">
      <div><h2>الگوهای پیامک سفارش</h2><p>اتصال قالب‌های تأییدشدهٔ SMS.ir به رخدادهای سفارش</p></div>
      <div className="work-row-actions">
        <SectionHelp section="sms-templates" label="راهنمای الگوی پیامک" />
        <Button size="small" variant="contained" startIcon={<AddOutlined />} disabled={!available.length || busy}
          onClick={() => open("new")}>الگوی جدید</Button>
      </div>
    </div>
    {!directory && !loadError && <LinearProgress aria-label="دریافت الگوهای پیامک" />}
    <div className="work-content-body compact-editor-stack">
      {loadError && <Alert severity="error" action={<Button onClick={() => setAttempt(n => n + 1)}>خواندن دوباره</Button>}>{loadError}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {directory && (configured.length ? <div className="table-scroll sms-template-table">
        <table aria-label="الگوهای تعریف‌شده">
          <thead><tr><th scope="col">رخداد سفارش</th><th scope="col">شناسهٔ SMS.ir</th>
            <th scope="col">پارامترها</th><th scope="col">عملیات</th></tr></thead>
          <tbody>{configured.map(item => <tr key={item.event}>
            <td><strong>{item.label}</strong></td>
            <td><bdi>{Number(item.template_id).toLocaleString("fa-IR", { useGrouping: false })}</bdi></td>
            <td>{item.parameters.map(parameter => <bdi className="sms-template-parameter" key={parameter.name}>{parameter.name}</bdi>)}</td>
            <td><div className="work-row-actions">
              <Button size="small" variant="outlined" aria-label={"ویرایش " + item.label} onClick={() => open("edit", item)}>ویرایش</Button>
              <Button size="small" color="error" aria-label={"حذف " + item.label} onClick={() => open("delete", item)}>حذف</Button>
            </div></td>
          </tr>)}</tbody>
        </table>
      </div> : <Alert severity="info">هنوز قالبی به رخدادهای سفارش وصل نشده است. برای شروع «الگوی جدید» را بزنید.</Alert>)}
    </div>
    <Dialog open={!!dialog} onClose={close} maxWidth={dialog === "delete" ? "xs" : "md"} fullWidth
      aria-labelledby="sms-template-dialog-title" PaperProps={{ component: "form", onSubmit: save }}>
      <DialogTitle id="sms-template-dialog-title">{dialog === "delete" ? "حذف اتصال الگو"
        : dialog === "edit" ? "ویرایش الگوی پیامک" : "الگوی پیامک جدید"}</DialogTitle>
      <DialogContent dividers className="compact-editor-stack">
        {error && <Alert severity="error">{error}</Alert>}
        {dialog === "delete" ? <div className="compact-editor-stack">
          <p>اتصال «{template?.label}» از چریوا حذف شود؟</p>
          <small>{template && !independentEvents.has(template.event) && hasDefault
            ? "پس از حذف، پیام‌های این رخداد از قالب عمومی مشتری استفاده می‌کنند."
            : "پیام‌هایی که به این قالب نیاز دارند تا ثبت یک قالب قابل‌استفاده در صف می‌مانند."}</small>
        </div> : <>
          {dialog === "new" && <ChoiceField label="رخداد سفارش" options={available.map(item => ({ id: item.event, name: item.label }))}
            value={selected} disabled={busy} onChange={select} />}
          {dialog === "edit" && <p><strong>{template?.label}</strong></p>}
          {template && <>
            <TextField size="small" label="شناسهٔ قالب تأییدشده" value={draft.template_id} required disabled={busy}
              inputProps={{ dir: "ltr", inputMode: "numeric", maxLength: 10 }} error={invalidID}
              helperText={invalidID ? "شناسه باید یک عدد صحیح مثبت باشد." : "شناسه را از بخش قالب‌ها در پنل SMS.ir بردارید."}
              onChange={event => { setDraft({ ...draft, template_id: event.target.value }); setError(""); }} />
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
                <Button size="small" disabled={busy} onClick={() => setDraft({ ...draft, parameters: draft.parameters.filter((_, i) => i !== index) })}>حذف پارامتر</Button>
              </div>)}
              <div className="work-row-actions">
                <Button size="small" variant="outlined" disabled={busy || draft.parameters.length >= template.fields.length}
                  onClick={() => setDraft({ ...draft, parameters: [...draft.parameters, { name: "", field: "" }] })}>افزودن پارامتر</Button>
              </div>
            </section>
            <section className="compact-editor-box">
              <h3>متن پیشنهادی برای ثبت در SMS.ir</h3>
              <p style={{ overflowWrap: "anywhere" }}>{template.sample}</p>
              {template.previous_text && <details><summary>متن ذخیره‌شده در روش قبلی</summary><p>{template.previous_text}</p></details>}
            </section>
          </>}
        </>}
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={close}>انصراف</Button>
        <Button type="submit" variant="contained" color={dialog === "delete" ? "error" : "primary"}
          disabled={dialog === "delete" ? busy || !template?.template_id : !canSave}>
          {busy ? "در حال ذخیره…" : dialog === "delete" ? "حذف اتصال" : "ذخیرهٔ اتصال الگو"}
        </Button>
      </DialogActions>
    </Dialog>
  </section>;
}
