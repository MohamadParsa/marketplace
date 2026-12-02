import { useState } from "react";
import { NewPasswordFields, readNewPassword } from "./password-forms";
export function TemporaryPassword<T>({
  token,
  surface,
  base = "",
  onComplete,
  onCancel,
}: {
  token: string;
  surface: string;
  base?: string;
  onComplete: (value: T) => void | Promise<void>;
  onCancel: () => void;
}) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <section className="identity-card identity-temporary" dir="rtl" aria-labelledby="temporary-password-title">
      <header className="identity-header">
        <h1 id="temporary-password-title">رمز شخصی خود را تعیین کنید</h1>
        <p>رمز تعیین‌شده توسط ادمین موقت است. برای ادامه یک رمز تازه انتخاب کنید.</p>
      </header>
      <form className="identity-form" aria-busy={busy}
        onSubmit={async (e) => {
          e.preventDefault();
          if (busy) return;
          setError("");
          try {
            const password = readNewPassword(new FormData(e.currentTarget));
            setBusy(true);
            const r = await fetch(base + `/${surface}/auth/complete-password`, {
              method: "POST",
              cache: "no-store",
              headers: {
                "Content-Type": "application/json",
                Authorization: `Bearer ${token}`,
              },
              body: JSON.stringify({ password }),
            });
            if (!r.ok)
              throw Error(
                r.status === 400
                  ? "رمز تازه معتبر نیست؛ از رمز موقت متفاوت باشد."
                  : "نشست معتبر نیست؛ دوباره وارد شوید.",
              );
            const next = (await r.json()) as T;
            await onComplete(next);
          } catch (e) {
            setError((e as Error).message);
          } finally {
            setBusy(false);
          }
        }}
      >
        <fieldset disabled={busy} className="identity-fields"><NewPasswordFields /></fieldset>
        {error && <p className="identity-feedback identity-error" role="alert">{error}</p>}
        <button type="submit" className="identity-primary" disabled={busy}>
          {busy ? "در حال ذخیره…" : "ثبت رمز شخصی و ادامه"}
        </button>
        <button type="button" className="identity-secondary" disabled={busy} onClick={onCancel}>
          خروج و بازگشت به ورود
        </button>
      </form>
    </section>
  );
}
