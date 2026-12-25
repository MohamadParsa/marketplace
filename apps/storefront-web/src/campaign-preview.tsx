import { useEffect, useState } from "react";

const consentKey = "cherriva-preview-campaign-consent";
const traceKey = "cherriva-preview-campaign-trace";
const idleMs = 30 * 60 * 1000;
const sources = ["bale", "sms", "email", "social", "seller", "search", "comparator", "referral"];
const media = ["organic", "referral", "sms", "email", "cpc"];
const contentSlots = ["banner", "hero", "post", "story", "catalog", "message"];
type Trace = { first: string; last: string; at: number };

function enabled() {
  return import.meta.env.VITE_CHERRIVA_LOCAL_PREVIEW === "true" &&
    ["localhost", "127.0.0.1"].includes(location.hostname) &&
    !(navigator as Navigator & { globalPrivacyControl?: boolean }).globalPrivacyControl;
}

function allowlistedReferrer() {
  if (!document.referrer) return "";
  const host = new URL(document.referrer).hostname.replace(/^www\./, "");
  const known: Record<string, string> = {
    "google.com": "google", "bale.ai": "bale", "torob.com": "torob",
    "iranmarket.app": "iranmarket", "instagram.com": "instagram",
  };
  return known[host] ?? "";
}

function touch(params: URLSearchParams, useReferrer: boolean) {
  const rawSource = params.get("utm_source") ?? "";
  const rawMedium = params.get("utm_medium") ?? "";
  const rawCampaign = params.get("utm_campaign") ?? "";
  const rawContent = params.get("utm_content") ?? "";
  const referrer = useReferrer ? allowlistedReferrer() : "";
  const source = sources.includes(rawSource) ? rawSource : referrer ? "referral" : "direct";
  const medium = source === "direct" ? "direct" : media.includes(rawMedium) ? rawMedium : "referral";
  const campaign = /^[a-z][a-z0-9-]{0,62}$/.test(rawCampaign) && !/[0-9]{5}/.test(rawCampaign) ? rawCampaign : "";
  const content = contentSlots.includes(rawContent) ? rawContent : "";
  return { value: [source, medium, campaign, content, referrer].join("|"), direct: source === "direct" };
}

function updateTrace(): Trace {
  const now = Date.now();
  const raw = sessionStorage.getItem(traceKey);
  const stored: Trace | undefined = raw ? JSON.parse(raw) as Trace : undefined;
  const existing = stored && now - stored.at < idleMs ? stored : undefined;
  const params = new URLSearchParams(location.search);
  const next = touch(params, !existing || params.has("utm_source"));
  const trace = existing
    ? { first: existing.first, last: next.direct ? existing.last : next.value, at: now }
    : { first: next.value, last: next.value, at: now };
  sessionStorage.setItem(traceKey, JSON.stringify(trace));
  return trace;
}

export function campaignRequestHeaders(): Record<string, string> {
  if (!enabled()) return {};
  try {
    if (sessionStorage.getItem(consentKey) !== "accepted") return {};
    const trace = updateTrace();
    return { "X-Cherriva-Campaign": trace.first + ";" + trace.last };
  } catch {
    return {};
  }
}

export function CampaignPreviewConsent({ url }: { url: string }) {
  const [disposition, setDisposition] = useState("");
  useEffect(() => {
    if (!enabled()) return;
    try { setDisposition(sessionStorage.getItem(consentKey) ?? ""); } catch { setDisposition("unavailable"); }
  }, []);
  if (!enabled() || disposition === "unavailable") return null;
  const isTagged = new URLSearchParams(url.split("?")[1]).has("utm_source");
  if (!disposition && !isTagged) return null;
  function choose(value: "accepted" | "declined") {
    try {
      sessionStorage.setItem(consentKey, value);
      if (value === "accepted") {
        updateTrace();
        void fetch("/storefront/activity/campaign-entry", {
          method: "POST",
          headers: campaignRequestHeaders(),
          cache: "no-store",
        }).catch(() => undefined);
      }
      else sessionStorage.removeItem(traceKey);
      setDisposition(value);
    } catch { setDisposition("unavailable"); }
  }
  return <aside className="campaign-preview-consent" aria-label="سنجش آزمایشی کمپین">
    {disposition === "accepted" ? <button type="button" onClick={() => choose("declined")}>توقف سنجش آزمایشی</button>
      : disposition === "declined" ? <button type="button" onClick={() => choose("accepted")}>فعال‌سازی سنجش آزمایشی</button>
      : <>
        <p>با اجازهٔ شما، منبع ورود در همین نشست آزمایشی برای گزارش کمپین ثبت می‌شود.</p>
        <button type="button" onClick={() => choose("accepted")}>اجازه می‌دهم</button>
        <button type="button" onClick={() => choose("declined")}>رد می‌کنم</button>
      </>}
  </aside>;
}
