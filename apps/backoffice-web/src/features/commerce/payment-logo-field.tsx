import { useEffect, useRef, useState } from "react";
import { Alert, Button, Stack } from "@mui/material";

type PaymentLogo = { logo_id?: string; logo_url?: string };
const base = import.meta.env.VITE_API_BASE_URL ?? "";

export function PaymentLogoField({ token, fallback, value, onChange, disabled }: {
  token: string;
  fallback: string;
  value: PaymentLogo;
  onChange: (value: PaymentLogo) => void;
  disabled: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const defaultURL = "/payment-logos/" + fallback;
  const uploadRequest = useRef<AbortController | null>(null);
  useEffect(() => () => uploadRequest.current?.abort(), []);
  async function upload(file: File) {
    setError("");
    if (file.size > 512 * 1024) {
      setError("حجم لوگو باید حداکثر ۵۱۲ کیلوبایت باشد.");
      return;
    }
    const request = new AbortController();
    uploadRequest.current = request;
    setBusy(true);
    try {
      const result = await fetch(base + "/backoffice/commerce/payment-logos", {
        method: "POST",
        headers: { Authorization: "Bearer " + token, "Content-Type": file.type || "application/octet-stream" },
        body: file,
        signal: request.signal,
      });
      if (!result.ok) throw Error("لوگو بارگذاری نشد. یک تصویر PNG، JPEG یا WebP با حداکثر ابعاد ۵۱۲ پیکسل انتخاب کنید.");
      const logo = await result.json() as PaymentLogo;
      if (!request.signal.aborted) onChange(logo);
    } catch (error) {
      if (!request.signal.aborted) setError(error instanceof Error ? error.message : "لوگو بارگذاری نشد.");
    } finally {
      if (!request.signal.aborted) setBusy(false);
    }
  }
  return <div className="gateway-settings-wide">
    <Stack direction="row" gap={1} alignItems="center" flexWrap="wrap">
      <img src={base + (value.logo_url || defaultURL)} width={36} height={36} style={{objectFit:"contain"}} alt="پیش‌نمایش لوگو" />
      <Button component="label" disabled={disabled || busy}>
        {busy ? "در حال بارگذاری…" : "آپلود لوگو"}
        <input hidden type="file" aria-label="فایل لوگو" accept="image/png,image/jpeg,image/webp" disabled={disabled || busy}
          onChange={event => {
            const file = event.currentTarget.files?.[0];
            event.currentTarget.value = "";
            if (file) void upload(file);
          }} />
      </Button>
      {value.logo_id && <Button disabled={disabled || busy} onClick={() => onChange({logo_id:"",logo_url:defaultURL})}>بازگشت به لوگوی پیش‌فرض</Button>}
    </Stack>
    {error && <Alert severity="error">{error}</Alert>}
  </div>;
}
