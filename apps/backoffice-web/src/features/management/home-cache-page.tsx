import { HomeContentNav } from "./home-content-nav";
import { dateTime } from "../../shared/format";
import { Alert, Button, Stack } from "@mui/material";
import { useRef, useState } from "react";
import { apiRequest } from "../../shared/api";
import { PageHeader } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";

type RefreshResult = { revision: number; warm: "rebuilt" | "pending" | "unavailable" };

export function HomeCachePage() {
  const { authToken } = useWorkspace();
  const request = useRef<string>();
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<(RefreshResult & {checkedAt: string})>();
  const [error, setError] = useState("");

  async function refresh() {
    if (busy) return;
    request.current ??= crypto.randomUUID();
    setBusy(true);
    setError("");
    setResult(undefined);
    try {
      const response = await apiRequest<RefreshResult>("/backoffice/home-cache/refresh", authToken, {}, request.current);
      setResult({...response,checkedAt:new Date().toISOString()});
      request.current = undefined;
    } catch (e) {
      setError(e instanceof Error ? e.message : "خالی‌کردن کش انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  return <>
    <PageHeader title="کش صفحهٔ اصلی چریوا" description="پاسخ عمومی صفحهٔ اصلی سایت چریوا تا پنج دقیقه در کش می‌ماند." areaNavigation={false} />
    <section className="work-queue">
      <HomeContentNav current="cache"/>
      <Stack alignItems="start" spacing={2} className="work-content-body">
        <Button variant="contained" disabled={busy} onClick={() => void refresh()}>
          {busy ? "در حال بازسازی…" : "خالی‌کردن و بازسازی کش صفحهٔ اصلی"}
        </Button>
        {error && <Alert severity="error">{error}</Alert>}
        {result && <Alert severity={result.warm === "rebuilt" ? "success" : "warning"}>
          <p>نتیجهٔ این بازسازی در {dateTime(result.checkedAt)}</p>
          {result.warm === "rebuilt" && "کش قبلی باطل شد و پاسخ تازه از فروشگاه ساخته شد."}
          {result.warm === "pending" && "کش قبلی باطل شد. نسخهٔ تازه با درخواست بعدی فروشگاه ساخته می‌شود."}
          {result.warm === "unavailable" && "کش قبلی باطل شد. بررسی بازسازی از مسیر فروشگاه موفق نبود."}
        </Alert>}
      </Stack>
    </section>
  </>;
}
