import { useEffect, useState } from "react";
import "./sms-campaign.css";

const consentKey = "cherriva:sms-analytics-consent:v1";
const sessionKey = "cherriva:sms-campaign-session:v1";
const endpoint = "/storefront/activity/sms-campaign-entry";
const sessionLifetime = 30 * 60 * 1000;
const sent = new Set<string>();
const contentByPath = new Map([
  ["/category/handsfree", "handsfree"],
  ["/category/power-bank", "powerbank"],
]);

type Choice = "accepted" | "declined";

function enabled() {
  return import.meta.env.PROD && location.protocol === "https:" &&
    ["www.cherriva.ir", "cherriva.ir"].includes(location.hostname) &&
    !(navigator as Navigator & { globalPrivacyControl?: boolean }).globalPrivacyControl;
}

function readConsent(): Choice | undefined {
  try {
    const value = localStorage.getItem(consentKey);
    if (value === "accepted" || value === "declined") return value;
  } catch { /* Analytics storage is optional. */ }
}

function readCampaign(url: string) {
  const page = new URL(url, location.origin);
  const campaign = page.searchParams.get("utm_campaign") ?? "";
  const content = contentByPath.get(page.pathname.replace(/\/$/, ""));
  if (content && page.searchParams.get("utm_content") === content &&
    page.searchParams.get("utm_source") === "cherriva" && page.searchParams.get("utm_medium") === "sms" &&
    /^[a-z][a-z0-9-]{0,62}$/.test(campaign) && !/[0-9]{5}/.test(campaign)) {
    return { campaign, content };
  }
}

function sendLanding(campaign: string, content: string) {
  try {
    const now = Date.now();
    const previous = JSON.parse(sessionStorage.getItem(sessionKey) ?? "null") as { id: string; at: number } | null;
    const id = previous && now >= previous.at && now - previous.at < sessionLifetime ? previous.id : crypto.randomUUID();
    sessionStorage.setItem(sessionKey, JSON.stringify({ id, at: now }));
    const key = [id, campaign, content].join("/");
    if (sent.has(key)) return;
    sent.add(key);
    void fetch(endpoint, {
      method: "POST",
      body: JSON.stringify({ session_id: id, campaign, content }),
      headers: { "Content-Type": "application/json" },
      credentials: "omit",
      cache: "no-store",
      keepalive: true,
      referrerPolicy: "origin",
    }).then(response => { if (!response.ok) sent.delete(key); }, () => sent.delete(key));
  } catch { /* A missing analytics API must not affect shopping. */ }
}

export function SMSCampaignConsent({ url }: { url: string }) {
  const active = enabled();
  const [choice, setChoice] = useState<Choice | undefined>(() => active ? readConsent() : undefined);
  const tagged = active ? readCampaign(url) : undefined;
  const campaign = tagged?.campaign;
  const content = tagged?.content;

  useEffect(() => {
    if (!active) return;
    const sync = (event: StorageEvent) => {
      if (event.key === consentKey || event.key === null) setChoice(readConsent());
    };
    addEventListener("storage", sync);
    return () => removeEventListener("storage", sync);
  }, [active]);

  useEffect(() => {
    if (choice === "accepted" && campaign && content) sendLanding(campaign, content);
  }, [choice, campaign, content]);

  if (!tagged) return null;

  function choose(value: Choice) {
    setChoice(value);
    try {
      localStorage.setItem(consentKey, value);
      if (value === "declined") sessionStorage.removeItem(sessionKey);
    } catch { /* Keep the choice in this page when storage is blocked. */ }
  }

  return <aside className="sms-campaign-consent" data-choice={choice} aria-label="آمار ورودی پیامک">
    {choice === "accepted"
      ? <button type="button" onClick={() => choose("declined")}>توقف ثبت آمار پیامک</button>
      : choice === "declined"
        ? <button type="button" onClick={() => setChoice(undefined)}>تنظیم آمار پیامک</button>
        : <>
        <p>با اجازهٔ شما ورود از این پیامک به‌صورت ناشناس در آمار چریوا ثبت می‌شود.</p>
        <button type="button" onClick={() => choose("accepted")}>اجازه می‌دهم</button>
        <button type="button" onClick={() => choose("declined")}>رد می‌کنم</button>
      </>}
  </aside>;
}
