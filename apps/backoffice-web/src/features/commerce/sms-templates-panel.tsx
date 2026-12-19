import { useEffect, useRef, useState, type FormEvent } from "react";
import { Alert, Button, LinearProgress, TextField } from "@mui/material";
import { ApiError, apiRequest } from "../../shared/api";
import { ChoiceField } from "../../shared/option-select";
import { SectionHelp } from "../../shared/section-help";

type Template = { event: string; label: string; text: string; default: string; customized: boolean };
type Directory = {
  version: number; max_length: number; message_limit: number;
  templates: Template[];
  placeholders: { name: string; label: string; example: string }[];
};
type SaveResult = { version: number; template: Template };
const endpoint = "/backoffice/integrations/sms/templates";
const parameter = /\{\{([a-z_]+)\}\}/g;

export function SMSTemplatesPanel({ token }: { token: string }) {
  const [directory, setDirectory] = useState<Directory>();
  const [selected, setSelected] = useState("order.accepted");
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [attempt, setAttempt] = useState(0);
  const textarea = useRef<HTMLTextAreaElement>(null);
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
  const text = drafts[selected] ?? template?.text ?? "";
  const variables = new Map(directory?.placeholders.map(field => [field.name, field.example]));
  const unrecognized = [...text.matchAll(parameter)].some(([, key]) => !variables.has(key)) ||
    /\{\{|\}\}/.test(text.replace(parameter, ""));
  const tooLong = [...text].length > (directory?.max_length ?? 500);
  const expanded = [...text.replace(parameter, (token, key: string) => variables.get(key) ?? token)];
  const limit = directory?.message_limit ?? 700;
  const preview = expanded.length > limit ? expanded.slice(0, limit - 1).join("") + "…" : expanded.join("");

  const change = (value: string) => {
    setDrafts(previous => ({ ...previous, [selected]: value }));
    setError("");
    setNotice("");
  };
  function insert(name: string) {
    const field = textarea.current;
    const start = field?.selectionStart ?? text.length;
    const end = field?.selectionEnd ?? text.length;
    const token = "{{" + name + "}}";
    const next = text.slice(0, start) + token + text.slice(end);
    if ([...next].length > (directory?.max_length ?? 500)) return;
    change(next);
    requestAnimationFrame(() => { field?.focus(); field?.setSelectionRange(start + token.length, start + token.length); });
  }
  async function save(event: FormEvent) {
    event.preventDefault();
    if (!template || !directory || busy || unrecognized || tooLong || !text.trim() || text.trim() === template.text) return;
    const input = { version: directory.version, event: selected, text: text.trim() };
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
      setNotice("الگوی پیامک ذخیره شد.");
    } catch (error) {
      setError(error instanceof ApiError && error.code === "invalid_sms_template" ? "متن الگو یا یکی از متغیرهای آن معتبر نیست."
        : error instanceof Error ? error.message : "ذخیرهٔ الگو انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  return <section className="work-queue" aria-label="الگوهای پیامک سفارش">
    <div className="dashboard-queue-heading">
      <div><h2>الگوهای پیامک سفارش</h2><p>متن پیامک مشتری را برای هر وضعیت جداگانه تنظیم کنید.</p></div>
      <SectionHelp section="sms-templates" label="راهنمای الگوی پیامک" />
    </div>
    {!directory && !error && <LinearProgress aria-label="دریافت الگوهای پیامک" />}
    <div className="work-content-body compact-editor-stack">
      {error && <Alert severity="error" action={<Button disabled={busy} onClick={() => setAttempt(n => n + 1)}>خواندن دوباره</Button>}>{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {directory && template && <form className="compact-editor-stack" onSubmit={save}>
        <ChoiceField label="رخداد سفارش" options={directory.templates.map(item => ({ id: item.event, name: item.label }))}
          value={selected} disabled={busy} onChange={value => { setSelected(value); setError(""); setNotice(""); }} />
        <TextField label="متن پیامک" inputRef={textarea} value={text} onChange={event => change(event.target.value)}
          disabled={busy} multiline minRows={4} maxRows={9} required
          error={unrecognized || tooLong}
          helperText={unrecognized ? "یکی از متغیرها ناشناخته یا ناقص است." : `${[...text].length.toLocaleString("fa-IR")} از ${directory.max_length.toLocaleString("fa-IR")} نویسه`} />
        <div className="compact-editor-box compact-editor-stack">
          <h3>درج متغیر در متن</h3>
          <div className="work-row-actions">
            {directory.placeholders.map(field => <Button key={field.name} size="small" variant="outlined" disabled={busy}
              title={"{{" + field.name + "}}"} onMouseDown={event => event.preventDefault()} onClick={() => insert(field.name)}>{field.label}</Button>)}
          </div>
        </div>
        <section className="compact-editor-box" aria-label="پیش‌نمایش پیامک">
          <h3>پیش‌نمایش با اطلاعات نمونه</h3>
          <p aria-live="polite" style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{preview}</p>
        </section>
        <div className="work-row-actions">
          <Button type="submit" variant="contained" disabled={busy || unrecognized || tooLong || !text.trim() || text.trim() === template.text}>
            {busy ? "در حال ذخیره…" : "ذخیرهٔ الگو"}
          </Button>
          <Button variant="outlined" disabled={busy || text === template.default} onClick={() => change(template.default)}>بازگرداندن متن پیش‌فرض</Button>
        </div>
      </form>}
    </div>
  </section>;
}
