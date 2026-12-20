import { useEffect, useId, useRef, useState } from "react";
import "./password-forms.css";

const resendDelay = 60_000;
const normalize = (value: string) => value.trim()
  .replace(/[۰-۹]/g, (digit) => String(digit.charCodeAt(0) - 1776))
  .replace(/[٠-٩]/g, (digit) => String(digit.charCodeAt(0) - 1632));

export function PasswordField({ name, label, autoComplete = "new-password", describedBy }: {
  name: string;
  label: string;
  autoComplete?: "current-password" | "new-password";
  describedBy?: string;
}) {
  const [visible, setVisible] = useState(false);
  const id = useId();
  return (
    <div className="identity-field">
      <label htmlFor={id}>{label}</label>
      <div className="identity-password-input">
        <input id={id} name={name} type={visible ? "text" : "password"} dir="ltr"
          autoComplete={autoComplete} aria-describedby={describedBy} required />
        <button type="button" className="identity-password-toggle" aria-controls={id}
          aria-label={`${visible ? "پنهان کردن" : "نمایش"} ${label}`}
          onClick={() => setVisible(!visible)}>{visible ? "پنهان" : "نمایش"}</button>
      </div>
    </div>
  );
}

export function NewPasswordFields() {
  const hint = useId();
  return (
    <>
      <PasswordField name="new_password" label="رمز عبور جدید" describedBy={hint} />
      <PasswordField name="confirm_password" label="تکرار رمز عبور جدید" />
      <p className="identity-hint" id={hint}>رمز باید بین ۸ تا ۷۲ بایت باشد.</p>
    </>
  );
}

export function readNewPassword(fields: FormData) {
  const password = String(fields.get("new_password") ?? "");
  const bytes = new TextEncoder().encode(password).length;
  if (bytes < 8 || bytes > 72) throw new Error("رمز باید بین ۸ تا ۷۲ بایت باشد.");
  if (password !== fields.get("confirm_password")) throw new Error("رمز جدید و تکرار آن یکسان نیستند.");
  return password;
}

export function PasswordSettings({ hasPassword, savePassword }: {
  hasPassword: boolean;
  savePassword: (password: string, currentPassword?: string) => Promise<void>;
}) {
  const title = useId();
  const [editing, setEditing] = useState(false);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const openButton = useRef<HTMLButtonElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  useEffect(() => {
    if (editing) formRef.current?.querySelector("input")?.focus();
    else if (saved) openButton.current?.focus();
  }, [editing, saved]);

  const configured = hasPassword || saved;
  return (
    <section className="identity-card identity-settings" aria-labelledby={title}>
      <header className="identity-header">
        <h2 id={title}>رمز عبور</h2>
        <p>{configured ? "با تغییر رمز، نشست‌های دیگر حساب بسته می‌شوند." : "برای ورود با رمز عبور، برای حسابتان رمز تعیین کنید."}</p>
      </header>
      {saved && !editing && <p className="identity-feedback identity-success" role="status">رمز عبور ذخیره شد.</p>}
      {editing ? (
        <form ref={formRef} className="identity-form" aria-busy={busy} onSubmit={async (event) => {
          event.preventDefault();
          if (busy) return;
          setError("");
          try {
            const fields = new FormData(event.currentTarget);
            const password = readNewPassword(fields);
            const currentPassword = hasPassword ? String(fields.get("current_password") ?? "") : undefined;
            if (hasPassword && !currentPassword) throw new Error("رمز عبور فعلی را وارد کنید.");
            setBusy(true);
            await savePassword(password, currentPassword);
            setSaved(true);
            setEditing(false);
          } catch (failure) {
            setError(failure instanceof Error ? failure.message : "ذخیرهٔ رمز انجام نشد. دوباره تلاش کنید.");
          } finally {
            setBusy(false);
          }
        }}>
          <fieldset disabled={busy} className="identity-fields">
            {hasPassword && <PasswordField name="current_password" label="رمز عبور فعلی" autoComplete="current-password" />}
            <NewPasswordFields />
          </fieldset>
          {error && <p className="identity-feedback identity-error" role="alert">{error}</p>}
          <div className="identity-actions">
            <button type="submit" className="identity-primary" disabled={busy}>
              {busy ? "در حال ذخیره…" : "ذخیرهٔ رمز عبور"}
            </button>
            <button type="button" className="identity-secondary" disabled={busy} onClick={() => {
              setEditing(false);
              setError("");
            }}>انصراف</button>
          </div>
        </form>
      ) : <button type="button" ref={openButton} className="identity-secondary" onClick={() => setEditing(true)}>
        {configured ? "تغییر رمز عبور" : "تعیین رمز عبور"}
      </button>}
    </section>
  );
}

export type RecoveryChallenge = { request_id: string; test_code?: string };

function recoveryError(error: unknown, action: "send" | "verify") {
  const code = error && typeof error === "object" && "code" in error ? error.code : "";
  if (code === "otp_rate_limit") return "امکان ارسال مجدد در حال حاضر وجود ندارد. کمی بعد دوباره تلاش کنید.";
  if (code === "invalid_password") return "رمز باید بین ۸ تا ۷۲ بایت باشد.";
  if (action === "send") return "ارسال کد انجام نشد. شمارهٔ موبایل متصل به حساب را بررسی کنید و دوباره تلاش کنید.";
  if (code === "invalid_or_expired_otp") return "کد بازیابی معتبر نیست یا منقضی شده است. کد را بررسی کنید یا دوباره بگیرید.";
  return "ثبت رمز انجام نشد. دوباره تلاش کنید.";
}

export function PasswordRecovery({ identifier, requestCode, resetPassword, onBack, onDone }: {
  identifier: string;
  requestCode: (phone: string) => Promise<RecoveryChallenge>;
  resetPassword: (input: { request_id: string; code: string; password: string }) => Promise<void>;
  onBack: () => void;
  onDone: (phone: string) => void;
}) {
  const initialPhone = normalize(identifier);
  const [phone, setPhone] = useState(/^09[0-9]{9}$/.test(initialPhone) ? initialPhone : "");
  const [challenge, setChallenge] = useState<RecoveryChallenge | null>(null);
  const [lastSend, setLastSend] = useState<{ phone: string; until: number } | null>(null);
  const [now, setNow] = useState(Date.now);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");
  const title = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const verificationForm = useRef<HTMLFormElement>(null);
  const remaining = lastSend?.phone === phone ? Math.max(0, Math.ceil((lastSend.until - now) / 1000)) : 0;
  useEffect(() => {
    if (!lastSend || done) return;
    const timer = window.setInterval(() => {
      const current = Date.now();
      setNow(current);
      if (current >= lastSend.until) window.clearInterval(timer);
    }, 1000);
    return () => window.clearInterval(timer);
  }, [lastSend, done]);
  useEffect(() => {
    if (challenge && !done) verificationForm.current?.querySelector("input")?.focus();
    else heading.current?.focus();
  }, [challenge, done]);

  async function send() {
    if (busy || remaining) return;
    setError("");
    if (!/^09[0-9]{9}$/.test(phone)) {
      setError("شماره موبایل را به‌صورت ۱۱ رقمی و با ۰۹ وارد کنید.");
      return;
    }
    setBusy(true);
    try {
      const next = await requestCode(phone);
      const sentAt = Date.now();
      setNow(sentAt);
      setLastSend({ phone, until: sentAt + resendDelay });
      setChallenge(next);
    } catch (failure) {
      setError(recoveryError(failure, "send"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="identity-recovery" aria-labelledby={title} aria-busy={busy}>
      <header className="identity-header">
        <h2 id={title} ref={heading} tabIndex={-1}>{done ? "رمز عبور تغییر کرد" : "بازیابی رمز عبور"}</h2>
        {done ? <p role="status">با رمز جدید وارد حساب شوید.</p> : challenge ? (
          <p>کد ارسال‌شده به <bdi dir="ltr">{phone}</bdi> را وارد کنید و رمز جدید را تعیین کنید.</p>
        ) : <p>برای دریافت کد بازیابی، شمارهٔ موبایل متصل به حساب را وارد کنید.</p>}
      </header>
      {done ? <button type="button" className="identity-primary" onClick={() => onDone(phone)}>رفتن به ورود</button> : (
        <>
          {challenge ? (
            <form key={challenge.request_id} ref={verificationForm} className="identity-form" onSubmit={async (event) => {
              event.preventDefault();
              if (busy) return;
              const fields = new FormData(event.currentTarget);
              const code = normalize(String(fields.get("code") ?? ""));
              setError("");
              if (!/^[0-9]{6}$/.test(code)) {
                setError("کد بازیابی را به‌صورت ۶ رقمی وارد کنید.");
                return;
              }
              let password: string;
              try {
                password = readNewPassword(fields);
              } catch (validationError) {
                setError((validationError as Error).message);
                return;
              }
              setBusy(true);
              try {
                await resetPassword({ request_id: challenge.request_id, code, password });
                setChallenge(null);
                setDone(true);
              } catch (failure) {
                setError(recoveryError(failure, "verify"));
              } finally {
                setBusy(false);
              }
            }}>
              <fieldset disabled={busy} className="identity-fields">
                <label className="identity-field">کد بازیابی
                  <input name="code" className="identity-otp" dir="ltr" inputMode="numeric" autoComplete="one-time-code" maxLength={6} required />
                </label>
                {challenge.test_code && <p className="identity-feedback">کد محیط آزمون <bdi>{challenge.test_code}</bdi></p>}
                <NewPasswordFields />
              </fieldset>
              {error && <p className="identity-feedback identity-error" role="alert">{error}</p>}
              <button type="submit" className="identity-primary" disabled={busy}>{busy ? "در حال انجام…" : "ثبت رمز جدید"}</button>
              <div className="identity-actions identity-recovery-links">
                <button type="button" className="identity-link" disabled={busy || remaining > 0} onClick={() => void send()}>
                  {remaining ? `ارسال مجدد تا ${remaining.toLocaleString("fa-IR")} ثانیه` : "ارسال مجدد کد"}
                </button>
                <button type="button" className="identity-link" disabled={busy} onClick={() => { setChallenge(null); setError(""); }}>
                  ویرایش شماره
                </button>
              </div>
            </form>
          ) : (
            <form className="identity-form" onSubmit={(event) => { event.preventDefault(); void send(); }}>
              <label className="identity-field">شماره موبایل حساب
                <input name="phone" type="tel" dir="ltr" autoComplete="tel-national" inputMode="tel"
                  value={phone} onChange={(event) => { setPhone(normalize(event.target.value)); setError(""); }}
                  maxLength={11} disabled={busy} required />
              </label>
              {error && <p className="identity-feedback identity-error" role="alert">{error}</p>}
              <button type="submit" className="identity-primary" disabled={busy || remaining > 0}>
                {busy ? "در حال ارسال…" : remaining ? `ارسال مجدد تا ${remaining.toLocaleString("fa-IR")} ثانیه` : "دریافت کد بازیابی"}
              </button>
            </form>
          )}
          <button type="button" className="identity-link identity-back" disabled={busy} onClick={onBack}>بازگشت به ورود</button>
        </>
      )}
    </section>
  );
}
