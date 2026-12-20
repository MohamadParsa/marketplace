import { useState } from "react";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { dateTime, money } from "../../shared/format";
import { DataTable } from "../../shared/components";

type Option = { value: string; label: string };
type PreviewRow = { row_number: number; status: string; reference: string; amount: number; effective_at: string; external_id?: string; order_reference?: string; error_code?: string };

const formatErrors: Record<string, string> = {
  missing_csv_column: "ستون‌های date، amount، reference و direction باید در سطر اول باشند.",
  invalid_csv: "فایل CSV خوانا نیست. از نمونهٔ همین صفحه استفاده کنید.",
  missing_file: "ابتدا فایل را انتخاب کنید.",
  file_too_large: "حجم فایل حداکثر ۸ مگابایت است.",
  invalid_zibal_xlsx: "فایل اکسل خوانا نیست. خروجی XLSX گزارش تراکنش‌ها را از پنل زیبال بگیرید.",
  missing_zibal_column: "ستون‌های شماره تراکنش، شماره سفارش، مبلغ سفارش، تاریخ پرداخت، کد مرجع و وضعیت در فایل زیبال لازم‌اند.",
  statement_row_limit: "فایل را به بخش‌های حداکثر ۲۰٬۰۰۰ ردیفی تقسیم کنید.",
  invalid_transaction_provider: "این قالب برای گزارش تراکنش‌های زیبال است.",
  invalid_provider_transaction: "شماره تراکنش، شناسه‌ها و کارمزدهای این ردیف را بررسی کنید.",
  statement_conflict: "صورت‌حساب یا ردیفی از آن قبلاً ثبت شده است. پیش‌نمایش را دوباره بگیرید.",
  invalid_statement_input: "حساب، درگاه و ردیف‌های فایل را بررسی کنید.",
  invalid_amount: "مبلغ ریالی باید عدد صحیح مثبت باشد.",
  invalid_direction: "جهت باید in یا out باشد.",
  missing_date: "تاریخ معتبر وارد کنید.",
  missing_reference: "شناسهٔ پیگیری را وارد کنید.",
  currency_mismatch: "واحد پول حساب با فایل هم‌خوان نیست.",
};

export function FinanceStatementImport({ token, accounts, gateways, canRecord, refresh, zibal }: {
  token: string;
  accounts: Option[];
  gateways: Option[];
  canRecord: boolean;
  refresh: () => Promise<unknown>;
  zibal?: Option;
}) {
  const [file, setFile] = useState<File>();
  const [source, setSource] = useState(zibal ? "provider_transaction" : "bank");
  const [origin, setOrigin] = useState(zibal?.value ?? "");
  const [preview, setPreview] = useState<PreviewRow[]>();
  const [skipped, setSkipped] = useState(0);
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
      if (!response.ok) {
        const problem = await response.json().catch(() => null);
        throw new Error(formatErrors[problem?.code] ?? (response.status === 403 ? "مجوز ثبت صورت‌حساب را ندارید." : "صورت‌حساب خوانده نشد. دوباره تلاش کنید."));
      }
      const result = await response.json() as { rows?: PreviewRow[]; batch?: { skipped_count?: number } };
      setSkipped(result.batch?.skipped_count ?? 0);
      if (stage === "preview") setPreview(result.rows ?? []);
      else {
        setPreview(undefined);
        await refresh();
        setNotice(zibal ? "تراکنش‌های زیبال ثبت شدند." : "ورود صورت‌حساب انجام شد.");
      }
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "ورود صورت‌حساب انجام نشد.");
    } finally { setBusy(false); }
  }
  if (!canRecord) return null;
  return <section className="work-queue">
    <h2>{zibal ? "ورود گزارش تراکنش‌های زیبال" : "ورود صورت‌حساب"}</h2>
    <p>{zibal ? "فایل XLSX «گزارش تراکنش‌ها» را از پنل زیبال انتخاب کنید. ردیف‌های موفق با مبلغ ریالی ثبت می‌شوند." : "فایل CSV را با تاریخ میلادی، مبلغ ریالی، شناسهٔ پیگیری و جهت واریز یا برداشت آماده کنید."}</p>
    {!zibal && <Button component="a" download="statement-example.csv" href={"data:text/csv;charset=utf-8," + encodeURIComponent("date,amount,reference,direction\n2026-12-14,8000000,EXAMPLE-001,in\n")}>دانلود نمونهٔ CSV</Button>}
    {source === "bank" && accounts.length === 0 && <Alert severity="info">ابتدا از «تنظیمات مالی»، بخش «حساب‌های بانکی و صندوق»، یک حساب بانکی ریالی فعال بسازید.</Alert>}
    <div className="work-filter-bar">
      {!zibal && <><TextField select label="منشأ صورت‌حساب" value={source} disabled={busy} onChange={event => { setSource(event.target.value); setOrigin(""); setPreview(undefined); }}>
        <MenuItem value="bank">بانک</MenuItem><MenuItem value="provider">درگاه</MenuItem>
      </TextField>
      <TextField select label={source === "bank" ? "حساب بانکی" : "درگاه"} value={origin} disabled={busy} onChange={event => { setOrigin(event.target.value); setPreview(undefined); }}>
        <MenuItem value="">انتخاب کنید</MenuItem>
        {(source === "bank" ? accounts : gateways).map(item => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}
      </TextField></>}
      <Button component="label" variant="outlined" disabled={busy}>
        {file?.name ?? (zibal ? "انتخاب فایل اکسل" : "انتخاب فایل CSV")}
        <input hidden type="file" accept={zibal ? ".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" : ".csv,text/csv"} onChange={event => { setFile(event.target.files?.[0]); setPreview(undefined); setSkipped(0); setNotice(""); setError(""); }} />
      </Button>
      <Button variant={preview ? "outlined" : "contained"} disabled={!file || !origin || busy} onClick={() => void run("preview")}>پیش‌نمایش فایل</Button>
      {preview && <Button variant="contained" disabled={busy || !preview.some(row => row.status === "valid") || preview.some(row => row.status === "invalid")} onClick={() => void run("import")}>{zibal ? "ثبت تراکنش‌ها" : "ثبت صورت‌حساب"}</Button>}
    </div>
    {error && <Alert severity="error">{error}</Alert>}
    {notice && <Alert severity="success">{notice}</Alert>}
    {skipped > 0 && <Alert severity="info">{skipped.toLocaleString("fa-IR")} ردیف با وضعیت غیر از «موفق» کنار گذاشته شد.</Alert>}
    {preview?.length === 0 && <Alert severity="info">ردیف قابل ثبت در فایل پیدا نشد.</Alert>}
    {preview && <DataTable rows={preview.map(row => ({ ...row, id: String(row.row_number) }))} showExport={false} columns={[
      ...(zibal ? [{ title: "شماره تراکنش", render: (row: PreviewRow) => row.external_id || "—" }, { title: "شناسهٔ سفارش", render: (row: PreviewRow) => row.order_reference || "—" }] : []),
      { title: "مرجع", render: row => row.reference }, { title: "تاریخ", render: row => row.effective_at && !row.effective_at.startsWith("0001") ? dateTime(row.effective_at) : "—" },
      { title: "مبلغ", render: row => money(row.amount) }, { title: "نتیجهٔ بررسی", render: row => row.status === "valid" ? "معتبر" : row.status === "duplicate" ? "تکراری" : formatErrors[row.error_code ?? ""] ?? "نامعتبر" },
    ]} />}
  </section>;
}
