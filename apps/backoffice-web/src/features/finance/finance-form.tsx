import { useState } from "react";
import { Alert, Button, Checkbox, Dialog, DialogActions, DialogContent, FormControlLabel, MenuItem, TextField } from "@mui/material";
import { GuidedFormTitle } from "../../shared/section-help";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { asciiDigits } from "../../../../../packages/date-controls/calendar";

export type FormValues = Record<string, string>;
export type FinanceField = {
  key: string;
  label: string;
  kind?: "number" | "boolean" | "date" | "multiline";
  options?: { value: string; label: string }[];
  required?: boolean;
  helper?: string;
};

export type FinanceEditor = {
  title: string;
  fields: FinanceField[];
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
export const localStart = (value: string) => value ? value + "T00:00:00+03:30" : undefined;
export const weekdayOptions = ["یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنج‌شنبه", "جمعه", "شنبه"].map((label, value) => ({ value: String(value), label }));
export const tehranToday = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Tehran", year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date());

export function FinanceForm({ editor, close }: { editor: FinanceEditor; close: () => void }) {
  const [values, setValues] = useState<FormValues>(editor.initial ?? {});
  const [key] = useState(() => crypto.randomUUID());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [preview, setPreview] = useState("");
  const change = (field: string, value: string) => {
    setValues(previous => ({ ...previous, [field]: value }));
    setPreview("");
  };
  async function submit(previewOnly = false) {
    if (busy) return;
    setError("");
    if (!previewOnly && editor.fields.some(field => field.required && !values[field.key]?.trim())) {
      setError("فیلدهای الزامی را تکمیل کنید.");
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
  return <Dialog open fullWidth maxWidth="md" onClose={busy ? undefined : close}>
    <GuidedFormTitle>{editor.title}</GuidedFormTitle>
    <form onSubmit={event => { event.preventDefault(); void submit(); }}>
      <DialogContent>
        {error && <Alert severity="error">{error}</Alert>}
        {preview && <Alert severity="info">{preview}</Alert>}
        <fieldset className="gateway-settings-fieldset" disabled={busy}>
          <div className="gateway-settings-grid">
            {editor.fields.map(field => field.kind === "boolean"
              ? <FormControlLabel key={field.key} label={field.label} control={<Checkbox checked={values[field.key] === "true"} onChange={event => change(field.key, String(event.target.checked))} />} />
              : field.kind === "date"
                ? <PersianDateField key={field.key} label={field.label} value={values[field.key] ?? ""} onChange={value => change(field.key, value)} />
                : <TextField key={field.key} label={field.label} required={field.required} select={!!field.options} multiline={field.kind === "multiline"}
                    minRows={field.kind === "multiline" ? 3 : undefined} value={values[field.key] ?? ""} helperText={field.helper}
                    inputProps={field.kind === "number" ? { inputMode: "numeric" } : undefined} onChange={event => change(field.key, event.target.value)}>
                    {field.options?.map(option => <MenuItem key={option.value} value={option.value}>{option.label}</MenuItem>)}
                  </TextField>)}
          </div>
        </fieldset>
      </DialogContent>
      <DialogActions>
        <Button onClick={close} disabled={busy}>انصراف</Button>
        {editor.preview && <Button onClick={() => void submit(true)} disabled={busy}>پیش‌نمایش</Button>}
        <Button type="submit" variant="contained" disabled={busy}>ذخیره</Button>
      </DialogActions>
    </form>
  </Dialog>;
}
