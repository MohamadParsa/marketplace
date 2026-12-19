import { Alert, Box, Button, LinearProgress, Stack } from "@mui/material";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { MultiChoiceField } from "../../shared/option-select";
import { useWorkspace } from "../../shared/workspace";

type Recipient = { user_id: string; channel: "sms" };
type Settings = { version: number; recipients: Recipient[] };
type View = Settings & {
  members: { user_id: string; name: string; phone: string }[];
  can_write: boolean;
  sms_available: boolean;
};

export function StoreOrderAlerts({ token, storeID, enabled, onBusyChange }: {
  token: string;
  storeID: string;
  enabled: boolean;
  onBusyChange: (busy: boolean) => void;
}) {
  const path = "/backoffice/stores/" + encodeURIComponent(storeID) + "/order-alerts";
  const { role } = useWorkspace();
  const queryKey = ["store-order-alerts", token, storeID];
  const cache = useQueryClient();
  const query = useQuery({ queryKey, enabled, queryFn: () => apiRequest<View>(path, token) });
  const [draft, setDraft] = useState<Recipient[]>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const operation = useRef({ body: "", key: "" });
  const view = query.data;

  if (!view) {
    if (query.error) return <Alert severity="error"
      action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>{query.error.message}</Alert>;
    return enabled ? <LinearProgress aria-label="دریافت تنظیمات اعلان سفارش" /> : null;
  }

  const members = new Map(view.members.map(member => [member.user_id, member]));
  const recipients = (draft ?? view.recipients).filter(recipient => members.has(recipient.user_id));
  const disabled = !view.can_write || busy;
  const choose = (next: Recipient[]) => {
    setDraft(next);
    setNotice("");
    setError("");
  };
  async function save(event: FormEvent) {
    event.preventDefault();
    if (!view || disabled) return;
    const body = { version: view.version, recipients };
    const payload = JSON.stringify(body);
    if (operation.current.body !== payload) operation.current = { body: payload, key: crypto.randomUUID() };
    setBusy(true);
    onBusyChange(true);
    setError("");
    setNotice("");
    try {
      const saved = await apiRequest<Settings>(path, token, body, operation.current.key);
      cache.setQueryData<View>(queryKey, { ...view, ...saved });
      setDraft(undefined);
      setNotice("گیرندگان پیامک ثبت سفارش ذخیره شدند.");
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : "ذخیرهٔ اعلان سفارش انجام نشد.");
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  }

  return <Box component="section" className="store-detail-box" aria-label="اعلان سفارش فروشگاه" sx={{ maxWidth: 760 }}>
    <h3>پیامک ثبت سفارش</h3>
    <p>با ثبت سفارش جدید، برای هر گیرندهٔ منتخب این فروشگاه یک پیامک ارسال می‌شود.</p>
    <Stack component="form" onSubmit={save} spacing={1.5}
      sx={{ maxWidth: 720, "& > .MuiAutocomplete-root": { flex: "0 0 auto" } }}>
      {view.version === 0 && view.members.length > 0 && <Alert severity="info">
        گیرندگان پیش‌فرض، اعضای فعال فروشگاه با دسترسی مشاهدهٔ سفارش هستند. برای انتخاب افراد مشخص، فهرست را تغییر دهید و ذخیره کنید.
      </Alert>}
      {error && <Alert severity="error" action={<Button type="button" onClick={() => void query.refetch()}>بارگذاری دوباره</Button>}>{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {!members.size ? <Alert severity="info">گیرنده‌ای پیدا نشد. در تب «اعضا» کاربر فعال با دسترسی مشاهدهٔ سفارش و موبایل معتبر تعریف کنید.</Alert> :
        <MultiChoiceField label="انتخاب کاربران دریافت‌کننده" compactSummary disabled={disabled}
          value={recipients.map(recipient => recipient.user_id)}
          options={view.members.map(member => ({ id: member.user_id, name: member.name + " · " + member.phone }))}
          onChange={ids => choose(ids.map(user_id => ({ user_id, channel: "sms" })))} />}
      {!view.sms_available && recipients.length > 0 && <Alert severity="warning" action={role === "super-admin" &&
        <Button component={Link} to="/commerce-settings?tab=integrations&service=sms&sms_view=templates" size="small">تنظیم قالب ثبت سفارش</Button>}>
        برای ارسال به فروشنده، کلید وب‌سرویس پیامک و قالب تأییدشدهٔ ثبت سفارش فروشنده را ثبت کنید.
      </Alert>}
      {view.can_write && <>
        <small>برای غیرفعال‌کردن اعلان‌های این فروشگاه، فهرست را خالی ذخیره کنید.</small>
        <Button type="submit" variant="contained" sx={{ alignSelf: "start" }}
          disabled={busy}>ذخیره گیرندگان پیامک</Button>
      </>}
    </Stack>
  </Box>;
}
