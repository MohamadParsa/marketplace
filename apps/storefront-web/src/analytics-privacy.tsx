import { useEffect, useLayoutEffect, useState, useSyncExternalStore } from "react";
import { analyticsMode, getAnalyticsConsent, setAnalyticsConsent, subscribeAnalyticsConsent, trackNavigation } from "./analytics";
import "./analytics-privacy.css";

const preferencesEvent = "cherriva:analytics-preferences";

export function AnalyticsPrivacy({ url }: { url: string }) {
  const consent = useSyncExternalStore(subscribeAnalyticsConsent, getAnalyticsConsent);
  const [settings, setSettings] = useState(false);

  useLayoutEffect(() => { trackNavigation(url); }, [url]);
  useEffect(() => {
    if (analyticsMode === "off") return;
    const show = () => setSettings(true);
    addEventListener(preferencesEvent, show);
    return () => removeEventListener(preferencesEvent, show);
  }, []);

  if (analyticsMode === "off" || (consent && !settings)) return null;
  return (
    <aside className="sf-analytics-privacy" aria-label="تنظیمات سنجش بازدید">
      <p>{analyticsMode === "dry-run"
        ? "حالت آزمون سنجش بازدید فعال است و رویدادها فقط در مرورگر نمایش داده می‌شوند."
        : "با اجازهٔ شما، بازدید و خرید برای بهبود سایت در سامانهٔ آمار بازدید چریوا سنجیده می‌شود."}
        {" "}انتخابتان را از پایین سایت می‌توانید تغییر دهید.</p>
      <div>
        <button type="button" className="lh-primary" onClick={() => { setAnalyticsConsent("granted"); setSettings(false); }}>
          اجازه می‌دهم
        </button>
        <button type="button" onClick={() => { setAnalyticsConsent("denied"); setSettings(false); }}>
          رد می‌کنم
        </button>
      </div>
    </aside>
  );
}

export function AnalyticsSettingsButton() {
  if (analyticsMode === "off") return null;
  return <button type="button" className="sf-analytics-settings"
    onClick={() => dispatchEvent(new Event(preferencesEvent))}>
    تنظیمات سنجش بازدید
  </button>;
}
