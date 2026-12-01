import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { MultiChoiceField } from "../../shared/option-select";
type Policy = {
  version: number;
  mode: "open" | "closed" | "roles";
  roles: string[];
  message: string;
  role_options: { id: string; name: string }[];
};
const labels = {
  open: "خرید برای همه فعال است",
  closed: "خرید و شارژ کیف پول متوقف است",
  roles: "خرید فقط برای نقش‌های منتخب فعال است",
};
export function PurchasePolicyPanel({ token }: { token: string }) {
  const [saved, setSaved] = useState<Policy | null>(null),
    [draft, setDraft] = useState<Policy | null>(null),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [busy, setBusy] = useState(false);
  const saving = useRef(false),
    generation = useRef(0),
    pending = useRef<{ fingerprint: string; key: string } | null>(null);
  const base = import.meta.env.VITE_API_BASE_URL ?? "";
  const load = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const r = await fetch(base + "/backoffice/commerce/purchase-policy", {
          headers: { Authorization: "Bearer " + token },
          cache: "no-store",
          signal,
        });
        if (!r.ok)
          throw Error(
            r.status === 403
              ? "کنترل فروش فقط در اختیار ادمین است."
              : "دریافت وضعیت فروش انجام نشد.",
          );
        const value = await r.json();
        if (!signal?.aborted) {
          setSaved(value);
          setDraft(value);
          setError("");
          pending.current = null;
        }
      } catch (e) {
        if (!signal?.aborted) setError((e as Error).message);
      }
    },
    [base, token],
  );
  useEffect(() => {
    generation.current++;
    setSaved(null);
    setDraft(null);
    const controller = new AbortController();
    void load(controller.signal);
    return () => {
      generation.current++;
      controller.abort();
    };
  }, [load]);
  async function save(e: FormEvent) {
    e.preventDefault();
    if (!draft || saving.current) return;
    const { role_options: _options, ...input } = draft;
    const fingerprint = JSON.stringify(input);
    if (pending.current?.fingerprint !== fingerprint)
      pending.current = { fingerprint, key: crypto.randomUUID() };
    const current = generation.current;
    saving.current = true;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const r = await fetch(base + "/backoffice/commerce/purchase-policy", {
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
      if (!r.ok)
        throw Error(
          r.status === 409
            ? "وضعیت فروش تغییر کرده است؛ پیش‌نویس حفظ شد، پیش از ذخیره دوباره تنظیمات را بازخوانی کنید."
            : "وضعیت یا نقش‌ها معتبر نیست؛ در حالت نقش‌های منتخب، حداقل یک نقش را انتخاب کنید.",
        );
      const value = await r.json();
      if (current !== generation.current) return;
      setSaved(value);
      setDraft(value);
      pending.current = null;
      setNotice(
        "تنظیمات کنترل فروش ذخیره شد و از همین حالا در سرور اعمال می‌شود.",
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
      <h2>کنترل امکان خرید</h2>
      {error && <Alert severity="error">{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {!saved && !error && <p role="status">دریافت وضعیت فروش…</p>}
      {saved && draft && (
        <>
          <Button disabled={busy} onClick={() => void load()}>
            بازخوانی تنظیمات فروش
          </Button>
          <details className="gateway-provider-section">
            <summary>
              <strong>وضعیت فعلی فروش سایت</strong>
              <span>{labels[saved.mode]}</span>
            </summary>
            <Alert severity="info">
              خانه، کالاها، سبد و حساب‌ها فعال می‌مانند. این تنظیم فقط ثبت و
              پرداخت سفارش پرداخت‌نشده و شارژ مستقل کیف پول را محدود می‌کند؛
              عملیات سفارش پرداخت‌شده، رسیدگی مالی و نتیجه پرداخت قبلاً آغازشده
              ادامه دارند.
            </Alert>
            <form onSubmit={(e) => void save(e)}>
              <fieldset className="gateway-settings-fieldset" disabled={busy}>
                <div className="gateway-settings-grid">
                  <TextField
                    select
                    size="small"
                    fullWidth
                    label="امکان خرید از سایت"
                    value={draft.mode}
                    onChange={(e) =>
                      setDraft({
                        ...draft,
                        mode: e.target.value as Policy["mode"],
                      })
                    }
                  >
                    <MenuItem value="open">فعال برای همه</MenuItem>
                    <MenuItem value="closed">توقف کامل خرید</MenuItem>
                    <MenuItem value="roles">فقط نقش‌های منتخب</MenuItem>
                  </TextField>
                  {draft.mode === "roles" && (
                    <MultiChoiceField
                      label="نقش‌های مجاز خرید و شارژ"
                      value={draft.roles}
                      options={draft.role_options}
                      onChange={(roles) => setDraft({ ...draft, roles })}
                    />
                  )}
                  <TextField
                    className="gateway-settings-wide"
                    fullWidth
                    size="small"
                    label="پیام محدودیت برای مشتری"
                    multiline
                    minRows={2}
                    maxRows={4}
                    value={draft.message}
                    inputProps={{ maxLength: 500 }}
                    helperText="این پیام به کاربر غیرمجاز نشان داده می‌شود. در توقف کامل حتی حساب ادمین هم از سایت خرید نمی‌کند."
                    onChange={(e) =>
                      setDraft({ ...draft, message: e.target.value })
                    }
                  />
                </div>
                <Button type="submit" variant="contained" disabled={busy}>
                  {busy ? "در حال ذخیره…" : "ذخیره کنترل فروش"}
                </Button>
              </fieldset>
            </form>
          </details>
        </>
      )}
    </section>
  );
}
