import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  Alert,
  Button,
  Checkbox,
  FormControlLabel,
  Switch,
  TextField,
} from "@mui/material";
import { MultiChoiceField } from "../../shared/option-select";
type Bale = {
  enabled: boolean;
  chat_id: string;
  backoffice_url: string;
  events: string[];
  token_configured: boolean;
};
type View = { version: number; bale: Bale; credentials_writable: boolean };
const options = [
  { id: "order.accepted", name: "ثبت سفارش" },
  { id: "order.paid", name: "پرداخت قطعی سفارش" },
  { id: "supply.exception", name: "عدم تأمین" },
  { id: "fulfillment.ship", name: "ارسال مرسوله" },
  { id: "fulfillment.deliver", name: "تحویل مرسوله" },
  { id: "request.created", name: "درخواست لغو یا مرجوعی" },
  { id: "support.ticket.created", name: "ثبت تیکت مشتری" },
  { id: "support.ticket.customer-replied", name: "پاسخ مشتری نیازمند رسیدگی" },
];
export function IntegrationSettingsPanel({ token }: { token: string }) {
  const [view, setView] = useState<View | null>(null),
    [draft, setDraft] = useState<Bale | null>(null),
    [secret, setSecret] = useState(""),
    [clear, setClear] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [notice, setNotice] = useState("");
  const pending = useRef<{ fingerprint: string; key: string } | null>(null),
    saving = useRef(false),
    generation = useRef(0);
  const base = import.meta.env.VITE_API_BASE_URL ?? "";
  const load = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const r = await fetch(base + "/backoffice/integrations", {
          headers: { Authorization: "Bearer " + token },
          cache: "no-store",
          signal,
        });
        if (!r.ok)
          throw Error(
            r.status === 403
              ? "تنظیمات ارتباطات فقط در دسترس ادمین است."
              : "دریافت تنظیمات انجام نشد.",
          );
        const v = (await r.json()) as View;
        if (!signal?.aborted) {
          setView(v);
          setDraft({
            ...v.bale,
            backoffice_url: v.bale.backoffice_url || window.location.origin,
          });
          setSecret("");
          setClear(false);
          setError("");
        }
      } catch (e) {
        if (!signal?.aborted) setError((e as Error).message);
      }
    },
    [base, token],
  );
  useEffect(() => {
    generation.current++;
    const c = new AbortController();
    setView(null);
    setDraft(null);
    setSecret("");
    setClear(false);
    pending.current = null;
    void load(c.signal);
    return () => {
      generation.current++;
      c.abort();
    };
  }, [load]);
  async function save(e: FormEvent) {
    e.preventDefault();
    if (!view || !draft || saving.current) return;
    const { token_configured: _configured, ...bale } = draft;
    const input = {
      version: view.version,
      bale: { ...bale, token: secret, clear_token: clear },
    };
    const fingerprint = JSON.stringify(input);
    if (pending.current?.fingerprint !== fingerprint)
      pending.current = { fingerprint, key: crypto.randomUUID() };
    const current = generation.current;
    saving.current = true;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const r = await fetch(base + "/backoffice/integrations", {
        method: "POST",
        cache: "no-store",
        headers: {
          Authorization: "Bearer " + token,
          "Content-Type": "application/json",
          "Idempotency-Key": pending.current.key,
        },
        body: fingerprint,
      });
      if (current !== generation.current) return;
      if (!r.ok) {
        const v = await r.json();
        throw Error(
          v.code === "gateway_key_unavailable"
            ? "کلید پایدار رمزنگاری سرور برای ذخیره توکن در دسترس نیست."
            : r.status === 409
              ? "تنظیمات تغییر کرده است؛ پیش‌نویس را نگه دارید و پس از بررسی دوباره بارگذاری کنید."
              : "تنظیمات معتبر نیست؛ توکن، شناسه گروه، آدرس پنل و رویدادها را بررسی کنید.",
        );
      }
      const v = (await r.json()) as View;
      setView(v);
      setDraft(v.bale);
      setSecret("");
      setClear(false);
      pending.current = null;
      setNotice(
        "تنظیمات بله ذخیره شد؛ فقط رویدادهای جدید و منتخب وارد صف می‌شوند.",
      );
    } catch (e) {
      if (current === generation.current) setError((e as Error).message);
    } finally {
      saving.current = false;
      if (current === generation.current) setBusy(false);
    }
  }
  return (
    <section className="panel">
      <h2>ارتباطات و سرویس‌ها</h2>
      {error && <Alert severity="error">{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {!view && !error && <p role="status">دریافت تنظیمات…</p>}
      {view && draft && (
        <details className="gateway-provider-section">
          <summary>
            <strong>اطلاع‌رسانی تیم در بله</strong>
            <span>{draft.enabled ? "فعال" : "غیرفعال"}</span>
          </summary>
          <form onSubmit={(e) => void save(e)}>
            {!view.credentials_writable && (
              <Alert severity="warning">
                کلید پایدار رمزنگاری سرور در دسترس نیست؛ ویرایش توکن و ارسال
                واقعی نیازمند تنظیم آن است.
              </Alert>
            )}
            <Alert severity="info">
              بازو را به گروه تیم اضافه کنید و اجازه ارسال بدهید. فقط شماره
              سفارش، فروشگاه، مبلغ و پیوند پنل ارسال می‌شود؛ موبایل، نشانی، کد
              ملی و OTP ارسال نمی‌شوند.
            </Alert>
            <fieldset disabled={busy} className="gateway-settings-fieldset">
              <div className="gateway-settings-grid">
                <div className="gateway-settings-wide">
                  <FormControlLabel
                    control={
                      <Switch
                        checked={draft.enabled}
                        onChange={(e) =>
                          setDraft({ ...draft, enabled: e.target.checked })
                        }
                      />
                    }
                    label="ارسال رویدادهای منتخب به گروه بله"
                  />
                </div>
                <TextField
                  fullWidth
                  size="small"
                  label="شناسه عددی گروه بله"
                  value={draft.chat_id}
                  inputProps={{ dir: "ltr", maxLength: 21 }}
                  onChange={(e) =>
                    setDraft({ ...draft, chat_id: e.target.value })
                  }
                />
                <TextField
                  fullWidth
                  size="small"
                  label="آدرس اصلی بک‌آفیس"
                  value={draft.backoffice_url}
                  helperText="آدرس پنل همین محیط؛ مانند https://backoffice.example.com"
                  inputProps={{ dir: "ltr", maxLength: 2048 }}
                  onChange={(e) =>
                    setDraft({ ...draft, backoffice_url: e.target.value })
                  }
                />
                <TextField
                  fullWidth
                  size="small"
                  label="توکن بازوی بله"
                  type="password"
                  autoComplete="new-password"
                  value={secret}
                  disabled={!view.credentials_writable}
                  helperText={
                    draft.token_configured
                      ? "توکن ذخیره شده است؛ برای حفظ آن خالی بگذارید."
                      : "توکن دریافتی از BotFather بله؛ محرمانه و رمز‌شده ذخیره می‌شود."
                  }
                  onChange={(e) => {
                    setSecret(e.target.value);
                    setClear(false);
                  }}
                  inputProps={{ dir: "ltr", maxLength: 300 }}
                />
                <MultiChoiceField
                  label="رویدادهای گروه"
                  value={draft.events}
                  options={options}
                  onChange={(events) => setDraft({ ...draft, events })}
                />
                {draft.token_configured && (
                  <FormControlLabel
                    control={
                      <Checkbox
                        checked={clear}
                        disabled={!view.credentials_writable}
                        onChange={(e) => {
                          setClear(e.target.checked);
                          setSecret("");
                        }}
                      />
                    }
                    label="توکن ذخیره‌شده حذف شود؛ ابتدا ارسال را غیرفعال کنید"
                  />
                )}
              </div>
              <Button type="submit" variant="contained" disabled={busy}>
                {busy ? "در حال ذخیره…" : "ذخیره تنظیمات بله"}
              </Button>
            </fieldset>
          </form>
        </details>
      )}
    </section>
  );
}
