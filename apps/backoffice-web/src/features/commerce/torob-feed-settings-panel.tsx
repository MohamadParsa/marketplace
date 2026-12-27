import { useEffect, useRef, useState, type FormEvent } from "react";
import { Alert, Button, Stack, TextField, Typography } from "@mui/material";
import { apiRequest, ApiError } from "../../shared/api";
import { SectionHelp } from "../../shared/section-help";

type Settings = { version: number; public_key: string };

const endpoint = "/backoffice/integrations/torob-feed";
const feedURL = "https://www.cherriva.ir/torob/feed/products";

export function TorobFeedSettingsPanel({ token }: { token: string }) {
  const [settings, setSettings] = useState<Settings>();
  const [publicKey, setPublicKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [reload, setReload] = useState(0);
  const pending = useRef({ payload: "", key: "" });

  useEffect(() => {
    let active = true;
    setError("");
    setNotice("");
    setSettings(undefined);
    void apiRequest<Settings>(endpoint, token).then(result => {
      if (!active) return;
      setSettings(result);
      setPublicKey(result.public_key);
    }).catch(() => {
      if (active) setError("خواندن تنظیمات فید ترب ممکن نشد.");
    });
    return () => { active = false; };
  }, [token, reload]);

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!settings || busy) return;
    const input = { version: settings.version, public_key: publicKey.trim() };
    const payload = JSON.stringify(input);
    if (pending.current.payload !== payload) pending.current = { payload, key: crypto.randomUUID() };
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await apiRequest<Settings>(endpoint, token, input, pending.current.key);
      setSettings(result);
      setPublicKey(result.public_key);
      setNotice("کلید عمومی ذخیره شد. اعمال آن روی فید تا ۱۵ ثانیه زمان می‌برد.");
    } catch (issue) {
      if (issue instanceof ApiError && issue.status === 409) {
        setError("تنظیمات هم‌زمان تغییر کرده‌اند. فرم را دوباره بارگذاری کنید.");
      } else if (issue instanceof ApiError && issue.status === 400) {
        setError("متن کامل کلید عمومی Ed25519 را از راهنمای رسمی ترب وارد کنید.");
      } else {
        setError("ذخیرهٔ تنظیمات فید ترب ممکن نشد.");
      }
    } finally {
      setBusy(false);
    }
  }

  return <section className="panel" aria-labelledby="torob-feed-title">
    <Stack direction="row" alignItems="center" spacing={1}>
      <Typography id="torob-feed-title" component="h2" variant="h6">فید محصولات ترب</Typography>
      <SectionHelp section="torob-feed" label="راهنمای فید ترب"/>
    </Stack>
    <Stack component="form" onSubmit={save} spacing={2} sx={{ maxWidth: 720, mt: 2 }}>
      <TextField size="small" label="نشانی فید برای ترب" value={feedURL}
        InputProps={{ readOnly: true }} inputProps={{ dir: "ltr" }}/>
      {error && <Alert severity="error"
        action={<Button disabled={busy} onClick={() => setReload(value => value + 1)}>بارگذاری دوباره</Button>}>{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {!settings && !error && <Typography role="status">دریافت تنظیمات…</Typography>}
      {settings && <>
        <TextField size="small" label="کلید عمومی ترب" required multiline minRows={3} value={publicKey}
          onChange={event => setPublicKey(event.target.value)} disabled={busy}
          inputProps={{ dir: "ltr", spellCheck: false, maxLength: 1024 }}
          helperText="فقط اگر ترب کلید عمومی جدید منتشر کرد، متن کامل PEM را جایگزین کنید."/>
        <Stack direction="row" spacing={1} flexWrap="wrap">
          <Button type="submit" variant="contained"
            disabled={busy || !publicKey.trim() || publicKey.trim() === settings.public_key}>ذخیرهٔ کلید</Button>
          <Button href="https://panel.torob.com/s/torob_api_token_guide" target="_blank" rel="noopener">راهنمای رسمی ترب</Button>
        </Stack>
      </>}
    </Stack>
  </section>;
}
