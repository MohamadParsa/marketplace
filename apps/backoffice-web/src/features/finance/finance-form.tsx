import { useState } from "react";
import { Alert, Button, Checkbox, Dialog, DialogActions, DialogContent, FormControlLabel, MenuItem, TextField } from "@mui/material";
import { GuidedFormTitle } from "../../shared/section-help";
import { PersianDateField, PersianDatesField } from "../../../../../packages/date-controls/persian-date-field";
import { asciiDigits, validISODate } from "../../../../../packages/date-controls/calendar";

export type FormValues = Record<string, string>;
export type FinanceField = {
  key: string;
  label: string;
  kind?: "number" | "boolean" | "date" | "dates" | "multiline";
  options?: FinanceOption[] | ((values: FormValues) => FinanceOption[]);
  required?: boolean;
  helper?: string;
  inputDirection?: "ltr";
  disabled?: boolean;
  clearOnChange?: string;
  wide?: boolean;
  displayEmpty?: boolean;
  showWhen?: (values: FormValues) => boolean;
};
type FinanceOption = { value: string; label: string };

export type FinanceEditor = {
  title: string;
  submitLabel?: string;
  destructive?: boolean;
  fields?: FinanceField[];
  sections?: { title: string; fields: FinanceField[] }[];
  initial?: FormValues;
  submit: (values: FormValues, key: string) => Promise<unknown>;
  preview?: (values: FormValues) => Promise<string>;
};

export const validMoney = (value: string) => {
  const clean = asciiDigits(value ?? "").replace(/[٬,\s]/g, "");
  const amount = clean === "" ? 0 : Number(clean);
  if (!Number.isSafeInteger(amount) || amount < 0) throw new Error("مبلغ یا تعداد باید یک عدد صحیح معتبر باشد.");
  return amount;
};

export function toRial(value: string) {
  const result = validMoney(value) * 10;
  if (!Number.isSafeInteger(result)) throw new Error("مبلغ با واحد ریال از محدودهٔ عددی بزرگ‌تر است.");
  return result;
}
export const localStart = (value: string) => value && validISODate(value) ? value + "T00:00:00+03:30" : undefined;
export const weekdayOptions = ["یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنج‌شنبه", "جمعه", "شنبه"].map((label, value) => ({ value: String(value), label }));
export const tehranDate = (iso?: string) => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Tehran", year: "numeric", month: "2-digit", day: "2-digit" }).format(iso ? new Date(iso) : new Date());
export const tehranToday = () => tehranDate();

export function FinanceForm({ editor, close }: { editor: FinanceEditor; close: () => void }) {
  const [values, setValues] = useState<FormValues>(editor.initial ?? {});
  const [key] = useState(() => crypto.randomUUID());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState("");
  const sections = (editor.sections ?? [{ title: "", fields: editor.fields ?? [] }]).map(section => ({
    ...section,
    fields: section.fields.filter(field => !field.showWhen || field.showWhen(values)),
  }));
  const change = (field: FinanceField, value: string) => {
    setValues(previous => ({
      ...previous,
      ...(field.clearOnChange ? { [field.clearOnChange]: "" } : {}),
      [field.key]: value,
    }));
    setPreview("");
  };
  async function submit(previewOnly = false) {
    if (busy) return;
    setError("");
    if (sections.some(section => section.fields.some(field => field.required && !values[field.key]?.trim()))) {
      setError("فیلدهای الزامی را تکمیل کنید.");
      return;
    }
    if (sections.some(section => section.fields.some(field => {
      const value = values[field.key];
      return !!value && (field.kind === "date" && !validISODate(value) || field.kind === "dates" && !value.split(",").every(validISODate));
    }))) {
      setError("تاریخ‌های فرم را بررسی کنید.");
      return;
    }
    setBusy(true);
    try {
      if (previewOnly && editor.preview) setPreview(await editor.preview(values));
      else { await editor.submit(values, key); close(); }
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "ثبت انجام نشد.");
    } finally { setBusy(false); }
  }
  return <Dialog open fullWidth maxWidth={editor.sections ? "md" : "sm"} scroll="paper" onClose={busy ? undefined : close}>
    <GuidedFormTitle>{editor.title}</GuidedFormTitle>
    <form className="finance-editor" onSubmit={event => { event.preventDefault(); void submit(); }}>
      <DialogContent dividers className="finance-editor-content">
        {error && <Alert severity="error">{error}</Alert>}
        {preview && <Alert severity="info">{preview}</Alert>}
        {sections.filter(section => section.fields.length).map(section => <fieldset key={section.title} className="finance-editor-section" disabled={busy}>
          {section.title && <legend>{section.title}</legend>}
          <div className="finance-editor-grid">
            {section.fields.map(field => field.kind === "boolean"
              ? <FormControlLabel key={field.key} className="finance-editor-toggle" label={field.label} control={<Checkbox disabled={busy || field.disabled} checked={values[field.key] === "true"} onChange={event => change(field, String(event.target.checked))} />} />
              : field.kind === "date"
                ? <PersianDateField key={field.key} label={field.label} required={field.required} disabled={busy || field.disabled} value={values[field.key] ?? ""} onChange={value => change(field, value)} />
                : field.kind === "dates"
                  ? <div key={field.key} className="finance-editor-wide"><PersianDatesField label={field.label} disabled={busy || field.disabled} values={(values[field.key] || "").split(",").filter(Boolean)} onChange={dates => change(field, dates.join(","))} /></div>
                  : <TextField key={field.key} fullWidth disabled={busy || field.disabled} label={field.label} required={field.required} select={!!field.options} multiline={field.kind === "multiline"}
                    className={field.wide || field.kind === "multiline" ? "finance-editor-wide" : undefined}
                    slotProps={field.displayEmpty ? { select: { displayEmpty: true }, inputLabel: { shrink: true } } : undefined}
                    minRows={field.kind === "multiline" ? 3 : undefined} value={values[field.key] ?? ""} helperText={field.helper}
                    inputProps={{ inputMode: field.kind === "number" ? "numeric" : undefined, dir: field.inputDirection }} onChange={event => change(field, event.target.value)}>
                    {(typeof field.options === "function" ? field.options(values) : field.options)?.map(option => <MenuItem key={option.value} value={option.value}>{option.label}</MenuItem>)}
                  </TextField>)}
          </div>
        </fieldset>)}
      </DialogContent>
      <DialogActions>
        <Button onClick={close} disabled={busy}>انصراف</Button>
        {editor.preview && <Button onClick={() => void submit(true)} disabled={busy}>پیش‌نمایش</Button>}
        <Button type="submit" variant="contained" color={editor.destructive ? "error" : "primary"} disabled={busy}>{editor.submitLabel ?? "ذخیره"}</Button>
      </DialogActions>
    </form>
  </Dialog>;
}
