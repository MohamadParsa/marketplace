import { useEffect, useState } from "react";
import { Alert, Button, TextField } from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import { PasswordSettings } from "../../../../../packages/identity-client/password-forms";
export function ProfilePage() {
  const { loadProfile, updateProfile } = useWorkspace();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [hasPassword, setHasPassword] = useState<boolean | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    let active = true;
    void loadProfile()
      .then((p) => {
        if (active) {
          setName(p.name);
          setEmail(p.email ?? "");
          setHasPassword(p.password_available);
        }
      })
      .catch(() => {
        if (active) setError("دریافت اطلاعات حساب انجام نشد.");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [loadProfile]);
  return (
    <>
      <div className="page-heading">
        <div>
          <h1>پروفایل و امنیت حساب</h1>
          <p>یک حساب برای خرید، مدیریت و عضویت فروشگاه</p>
        </div>
      </div>
      <div className="staff-profile-grid">
        <section className="panel staff-profile-details" aria-labelledby="staff-profile-title">
          <h2 id="staff-profile-title">اطلاعات حساب</h2>
          {error && <Alert severity="error">{error}</Alert>}
          {notice && <Alert severity="success">{notice}</Alert>}
          {loading ? (
            <p role="status">در حال دریافت حساب…</p>
          ) : hasPassword !== null && (
            <form
              className="staff-profile-form"
              onSubmit={(e) => {
                e.preventDefault();
                if (busy) return;
                setBusy(true);
                setError("");
                setNotice("");
                void updateProfile({ name, email })
                  .then(() => {
                    setNotice("اطلاعات حساب ذخیره شد.");
                  })
                  .catch((e) =>
                    setError(e instanceof Error ? e.message : "ذخیره انجام نشد."),
                  )
                  .finally(() => setBusy(false));
              }}
            >
              <TextField
                label="نام"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
                inputProps={{ maxLength: 160 }}
              />
              <TextField
                label="ایمیل اختیاری"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                type="email"
                inputProps={{ dir: "ltr", maxLength: 254 }}
                autoComplete="email"
                helperText="ورود با ایمیل فقط با رمز عبور انجام می‌شود."
              />
              <Button type="submit" variant="contained" disabled={busy}>
                ذخیره حساب
              </Button>
            </form>
          )}
        </section>
        {hasPassword !== null && <PasswordSettings hasPassword={hasPassword} savePassword={(password) => updateProfile({ password })} />}
      </div>
    </>
  );
}
