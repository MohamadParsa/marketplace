import { useState } from "react";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { dateTime, money } from "../../shared/format";
import { DataTable } from "../../shared/components";

type Option = { value: string; label: string };
type PreviewRow = { id?: string; row_number: number; status: string; reference: string; amount: number; effective_at: string; error_code?: string };

export function FinanceStatementImport({ token, accounts, gateways, canRecord, refresh }: {
  token: string;
  accounts: Option[];
  gateways: Option[];
  canRecord: boolean;
  refresh: () => Promise<unknown>;
}) {
  const [file, setFile] = useState<File>();
  const [source, setSource] = useState("bank");
  const [origin, setOrigin] = useState("");
  const [preview, setPreview] = useState<PreviewRow[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  async function run(stage: "preview" | "import") {
    if (!file || !origin || busy) return;
    setError("");
    setNotice("");
    setBusy(true);
    try {
      const body = new FormData();
      body.set("file", file);
      body.set("source_type", source);
      body.set(source === "bank" ? "account_id" : "provider_id", origin);
      body.set("currency", "IRR");
      const response = await fetch((import.meta.env.VITE_API_BASE_URL ?? "") + "/backoffice/finance/statements/" + stage, {
        method: "POST", headers: { Authorization: "Bearer " + token }, body,
      });
      if (!response.ok) throw new Error("صورت‌حساب خوانده نشد. قالب CSV، ستون‌ها، دسترسی و مرجع فایل را بررسی کنید.");
      const result = await response.json() as { rows?: PreviewRow[] };
      if (stage === "preview") setPreview(result.rows ?? []);
      else {
        setPreview(undefined);
        await refresh();
        setNotice("ورود صورت‌حساب انجام شد.");
      }
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "ورود صورت‌حساب انجام نشد.");
    } finally { setBusy(false); }
  }
  if (!canRecord) return null;
  return <section className="work-queue">
    <h2>ورود صورت‌حساب</h2>
    <p>فایل CSV با ستون‌های date، amount، reference و direction. تاریخ باید کامل با منطقهٔ زمانی و مبلغ به ریال باشد.</p>
    <div className="work-filter-bar">
      <TextField select label="منشأ صورت‌حساب" value={source} disabled={busy} onChange={event => { setSource(event.target.value); setOrigin(""); setPreview(undefined); }}>
        <MenuItem value="bank">بانک</MenuItem><MenuItem value="provider">درگاه</MenuItem>
      </TextField>
      <TextField select label={source === "bank" ? "حساب بانکی" : "درگاه"} value={origin} disabled={busy} onChange={event => { setOrigin(event.target.value); setPreview(undefined); }}>
        <MenuItem value="">انتخاب کنید</MenuItem>
        {(source === "bank" ? accounts : gateways).map(item => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}
      </TextField>
      <Button component="label" disabled={busy}>
        {file?.name ?? "انتخاب فایل CSV"}
        <input hidden type="file" accept=".csv,text/csv" onChange={event => { setFile(event.target.files?.[0]); setPreview(undefined); }} />
      </Button>
      <Button disabled={!file || !origin || busy} onClick={() => void run("preview")}>پیش‌نمایش صورت‌حساب</Button>
      {preview && <Button variant="contained" disabled={busy || !preview.some(row => row.status === "valid") || preview.some(row => row.status === "invalid")} onClick={() => void run("import")}>ثبت صورت‌حساب</Button>}
    </div>
    {error && <Alert severity="error">{error}</Alert>}
    {notice && <Alert severity="success">{notice}</Alert>}
    {preview && <DataTable rows={preview.map(row => ({ ...row, id: String(row.row_number) }))} showExport={false} columns={[
      { title: "مرجع", render: row => row.reference }, { title: "تاریخ", render: row => row.effective_at && !row.effective_at.startsWith("0001") ? dateTime(row.effective_at) : "—" },
      { title: "مبلغ", render: row => money(row.amount) }, { title: "نتیجهٔ بررسی", render: row => row.status === "valid" ? "معتبر" : row.status === "duplicate" ? "تکراری" : row.error_code ?? "نامعتبر" },
    ]} />}
  </section>;
}
