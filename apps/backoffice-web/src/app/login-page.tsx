import { useState } from "react";
import { Alert, Button, TextField } from "@mui/material";
import {
  LockOutlined,
  PersonOutline,
  StorefrontOutlined,
} from "@mui/icons-material";
import { api, showTestOTP } from "../shared/api";
import type { Session } from "../shared/types";
import type { StaffLoginSurface } from "../shared/staff-login-surface";
import { PasswordRecovery } from "../../../../packages/identity-client/password-forms";
const normalize = (value: string) =>
  value
    .trim()
    .replace(/[۰-۹]/g, (c) => String(c.charCodeAt(0) - 1776))
    .replace(/[٠-٩]/g, (c) => String(c.charCodeAt(0) - 1632));
export function LoginPage({ onLogin, surface="backoffice", onSurfaceChange }: { onLogin: (s: Session) => void; surface?: StaffLoginSurface; onSurfaceChange: (s: StaffLoginSurface) => void }) {
  const [identifier, setIdentifier] = useState("");
  const [stage, setStage] = useState<
    "identifier" | "password" | "otp" | "recovery"
  >("identifier");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [challenge, setChallenge] = useState("");
  const [testCode, setTestCode] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const isEmail = identifier.includes("@");
  async function run(fn: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(e instanceof Error ? e.message : "ارتباط با سرور برقرار نشد.");
    } finally {
      setBusy(false);
    }
  }
  function reset() {
    setStage("identifier");
    setPassword("");
    setCode("");
    setChallenge("");
    setError("");
    setTestCode("");
    setNotice("");
  }
  function choose(method: "password" | "otp") {
    if (busy) return;
    const value = normalize(identifier);
    const email = /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value);
    if (!/^09\d{9}$/.test(value) && !email) {
      setError("شماره موبایل یا ایمیل معتبر وارد کنید.");
      return;
    }
    if (method === "otp" && email) {
      setError("برای ورود با ایمیل از رمز عبور استفاده کنید.");
      return;
    }
    const normalized = email ? value.toLowerCase() : value;
    setIdentifier(normalized);
    setError("");
    setPassword("");
    setCode("");
    setChallenge("");
    setTestCode("");
    setNotice("");
    void run(async () => {
      const target = email ? surface : (await api.resolveStaffLogin(normalized, surface)).surface;
      if (target !== surface) {
        setNotice(target === "seller"
          ? "دسترسی این شماره مربوط به اعضای فروشگاه است؛ به مسیر ورود فروشگاه منتقل شدید."
          : "دسترسی این شماره مربوط به کارکنان بک‌آفیس است؛ به مسیر ورود بک‌آفیس منتقل شدید.");
        onSurfaceChange(target);
      }
      if (method === "password") setStage("password");
      else {
        const result = await api.requestCode(normalized, target);
        setChallenge(result.request_id);
        setTestCode(showTestOTP ? result.test_code ?? "" : "");
        setStage("otp");
      }
    });
  }
  return (
    <div className="login-layout design-a-login">
      <section className="login-story">
        <div className="login-brand-row">
          <img
            src="/brand/cherriva-wordmark-white.svg"
            alt="Cherriva"
            width="180"
            height="50"
          />
          <span>
            یک حساب
            <br />
            برای همه نقش‌ها
          </span>
        </div>
        <div className="login-story-copy">
          <span className="overline">همان شما، در هر نقش</span>
          <h1>
            یک حساب،
            <br />
            چند تجربه.
            <br />
            <em>ساده و یکپارچه.</em>
          </h1>
          <p>
            خرید کنید، در بک‌آفیس فعالیت کنید یا عضو فروشگاه باشید؛
            <br />
            همه با یک هویت و دسترسی‌های مشخص.
          </p>
        </div>
        <div className="login-identity-card">
          <div>
            <PersonOutline />
            <span>
              <b>کاربر واحد</b>
              <small>خریدار، مدیر و عضو فروشگاه</small>
            </span>
          </div>
          <div>
            <StorefrontOutlined />
            <span>
              <b>دسترسی متناسب با نقش</b>
              <small>یک تجربه مشترک، با محدوده‌های مستقل</small>
            </span>
          </div>
        </div>
        <div className="story-footer">
          <span>Cherriva / فضای مدیریت</span>
        </div>
      </section>
      <section className="login-form">
        <div className="login-card">
          {stage === "recovery" ? <PasswordRecovery
            identifier={identifier}
            requestCode={(phone) => api.requestPasswordRecovery(phone, surface)}
            resetPassword={(input) => api.recoverPassword(input, surface)}
            onBack={reset}
            onDone={(phone) => { reset(); setIdentifier(phone); setStage("password"); }}
          /> : <>
          <div className="login-icon-box">
            <LockOutlined />
          </div>
          <h2>
            {stage === "identifier"
              ? "ورود به فضای مدیریت"
              : stage === "password"
                  ? "ورود با رمز عبور"
                  : "کد یک‌بارمصرف را وارد کنید"}
          </h2>
          <p>
            {stage === "identifier"
              ? "با شماره موبایل یا ایمیل متصل به حساب خود وارد شوید."
              : isEmail
                ? "ورود با ایمیل، با رمز عبور حساب انجام می‌شود."
                : "ورود با رمز عبور یا دریافت کد روی شماره موبایل."}
          </p>
          <div className="login-surface-picker" role="group" aria-label="انتخاب محیط ورود">
            <span>می‌خواهید وارد کدام بخش شوید؟</span>
            <div>
              <Button variant={surface === "backoffice" ? "contained" : "outlined"} aria-pressed={surface === "backoffice"}
                disabled={busy} startIcon={<PersonOutline />} onClick={() => { reset(); onSurfaceChange("backoffice"); }}>
                کارکنان بک‌آفیس
              </Button>
              <Button variant={surface === "seller" ? "contained" : "outlined"} aria-pressed={surface === "seller"}
                disabled={busy} startIcon={<StorefrontOutlined />} onClick={() => { reset(); onSurfaceChange("seller"); }}>
                اعضای فروشگاه
              </Button>
            </div>
          </div>
          {notice && <Alert severity="info" role="status" sx={{ mt: 2 }}>{notice}</Alert>}
          {stage !== "identifier" && (
            <div className="login-identifier">
              <b dir="ltr">{identifier}</b>
              <button disabled={busy} onClick={reset}>
                تغییر نام کاربری
              </button>
            </div>
          )}
          {error && (
            <Alert severity="error" sx={{ my: 2 }}>
              {error}
            </Alert>
          )}
          {stage === "identifier" && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                choose("password");
              }}
            >
              <TextField
                fullWidth
                label="شماره موبایل یا ایمیل"
                autoComplete="username"
                value={identifier}
                disabled={busy}
                onChange={(e) => { setIdentifier(e.target.value); setError(""); }}
                inputProps={{ dir: "ltr", maxLength: 254 }}
                required
              />
              <Button
                type="submit"
                fullWidth
                variant="contained"
                size="large"
                disabled={busy}
              >
                ورود با رمز عبور
              </Button>
              <Button
                type="button"
                fullWidth
                variant="outlined"
                size="large"
                disabled={busy || isEmail}
                onClick={() => choose("otp")}
              >
                دریافت کد یک‌بارمصرف
              </Button>
            </form>
          )}
          {stage === "password" && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void run(async () =>
                  onLogin(await api.passwordLogin(identifier, password,surface)),
                );
              }}
            >
              <input type="hidden" name="username" autoComplete="username" value={identifier}/><TextField
                fullWidth
                label="رمز عبور"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                inputProps={{ dir: "ltr", maxLength: 128 }}
                required
              />
              <Button
                type="submit"
                fullWidth
                variant="contained"
                size="large"
                disabled={busy}
              >
                ورود با رمز عبور
              </Button>
              {!isEmail && (
                <Button
                  fullWidth
                  disabled={busy}
                  onClick={() => {
                    reset();
                  }}
                >
                  انتخاب روش دیگر
                </Button>
              )}
            </form>
          )}
          {stage === "otp" && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void run(async () =>
                  onLogin(await api.verify(challenge, normalize(code),surface)),
                );
              }}
            >
              {testCode && (
                <Alert severity="warning" sx={{ my: 2 }}>
                  کد آزمون: {testCode}
                </Alert>
              )}
              <TextField
                fullWidth
                label="کد یک‌بارمصرف"
                autoComplete="one-time-code"
                value={code}
                onChange={(e) => setCode(normalize(e.target.value))}
                inputProps={{
                  dir: "ltr",
                  inputMode: "numeric",
                  pattern: "[0-9]{6}",
                  maxLength: 6,
                }}
                required
              />
              <Button
                fullWidth
                type="submit"
                variant="contained"
                size="large"
                disabled={busy}
              >
                ورود به پنل
              </Button>
              <Button
                fullWidth
                disabled={busy}
                onClick={() => {
                  reset();
                }}
              >
                انتخاب روش دیگر
              </Button>
            </form>
          )}
          <Button className="staff-recovery-link" type="button" disabled={busy} onClick={() => {
            reset();
            setStage("recovery");
          }}>رمز عبور را فراموش کرده‌ام</Button>
          <p className="login-security-note">
            ورود به این بخش فقط برای کاربران دارای دسترسی مجاز است.
          </p>
          </>}
        </div>
      </section>
    </div>
  );
}
