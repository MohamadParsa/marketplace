import { EditorTabs } from "../../shared/editor-tabs";
import { PageHeader, Status } from "../../shared/components";
import { SectionHelp } from "../../shared/section-help";
import { useSearchParams } from "react-router-dom";
import { useEffect, useState } from "react";
import { Alert, Button, TextField } from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import { PasswordSettings } from "../../../../../packages/identity-client/password-forms";
export function ProfilePage() {
  const { loadProfile, updateProfile } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const tab = params.get("tab") === "security" ? "security" : "account";
  const setTab = (next: string) => {
    const query = new URLSearchParams(params);
    if (next === "security") query.set("tab", next);
    else query.delete("tab");
    setParams(query);
  };
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [currentPassword, setCurrentPassword] = useState("");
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
      <PageHeader title="پروفایل و امنیت حساب" description="مشخصات خود و روش ورود به پنل را مدیریت کنید."
        action={<SectionHelp section="profile" label="راهنمای حساب کاربری"/>} areaNavigation={false}/>
      <EditorTabs contained label="تنظیمات حساب" value={tab} onChange={setTab} disabled={busy} panels={[
        {id:"account",label:"اطلاعات حساب",content:
        <div className="work-editor-layout profile-settings-layout"><section className="work-editor-main staff-profile-details" aria-labelledby="staff-profile-title">
          <h2 id="staff-profile-title">اطلاعات حساب</h2>
          {error && <Alert severity="error">{error}</Alert>}
          {notice && <Alert severity="success">{notice}</Alert>}
          {loading ? (
            <p role="status">در حال دریافت حساب…</p>
          ) : hasPassword !== null && (
            <form
              className="staff-profile-form compact-editor-stack"
              onSubmit={(e) => {
                e.preventDefault();
                if (busy) return;
                setBusy(true);
                setError("");
                setNotice("");
                void updateProfile({ name, email, ...(currentPassword ? { current_password: currentPassword } : {}) })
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
              {hasPassword && <TextField
                label="رمز عبور فعلی برای تغییر اطلاعات حساس"
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                type="password"
                autoComplete="current-password"
                inputProps={{ dir: "ltr", maxLength: 72 }}
              />}
              <Button type="submit" variant="contained" disabled={busy}>
                ذخیره حساب
              </Button>
            </form>
          )}
        </section>
        <aside className="work-editor-preview" aria-label="روش ورود به حساب">
          <h2>ورود به حساب</h2>
          {hasPassword !== null && <div className="work-stack">
            <Status value={hasPassword ? "active" : "pending"} text={hasPassword ? "رمز تعیین شده است" : "رمز تعیین نشده است"}/>
            <p>برای تنظیم یا تغییر رمز، بخش «رمز و امنیت» را باز کنید.</p>
            <div className="work-row-actions"><Button size="small" variant="outlined" disabled={busy} onClick={() => setTab("security")}>رمز و امنیت</Button></div>
          </div>}
        </aside></div>},
        {id:"security",label:"رمز و امنیت",content:hasPassword !== null && <PasswordSettings hasPassword={hasPassword} savePassword={async (password, currentPassword) => {
          await updateProfile({ password, ...(currentPassword ? { current_password: currentPassword } : {}) });
          setHasPassword(true);
        }} />},
      ]}/>
    </>
  );
}
