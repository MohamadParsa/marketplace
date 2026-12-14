import { createContext, useContext, useEffect, useLayoutEffect, useState, type ReactNode } from "react";

export const vitrineThemes = {
  cherriva: { primary: "#8b2450", secondary: "#691737", background: "#fbf3f6" },
  gold: { primary: "#765016", secondary: "#50320f", background: "#fcf9f2" },
  digital: { primary: "#354ad4", secondary: "#202e68", background: "#f4f6fb" },
  pet: { primary: "#215842", secondary: "#174534", background: "#fbf8f2" },
} as const;

export type VitrineTheme = keyof typeof vitrineThemes;
type Palette = { primary: string; secondary: string; background: string };
export type StorefrontVitrine = {
  id: string;
  kind: "main" | "category" | "seller";
  name: string;
  logo_url?: string;
  canonical_host?: string;
  theme: VitrineTheme;
  palette?: Partial<Palette>;
};
const api = import.meta.env.VITE_API_BASE_URL ?? "";
const defaultLogo = "/brand/cherriva-wordmark.svg";
const main: StorefrontVitrine = { id: "", kind: "main", name: "چریوا", theme: "cherriva" };
const VitrineContext = createContext<StorefrontVitrine>(main);
const color = /^#[\da-f]{6}$/i;

function isTheme(value: unknown): value is VitrineTheme {
  return typeof value === "string" && Object.prototype.hasOwnProperty.call(vitrineThemes, value);
}

function localPreview(): StorefrontVitrine | undefined {
  if (!import.meta.env.DEV) return;
  const query = new URLSearchParams(location.search);
  const theme = query.get("vitrine_theme");
  if (!isTheme(theme)) return;
  const primary = query.get("vitrine_color") ?? "";
  return { ...main, id: "local-theme-preview", theme, palette: color.test(primary) ? { primary } : undefined };
}

function validSite(data: Partial<StorefrontVitrine>): data is StorefrontVitrine {
  return typeof data.id === "string" && typeof data.name === "string" && !!data.name.trim() &&
    (data.kind === "main" || data.kind === "seller" || data.kind === "category") &&
    isTheme(data.theme);
}

function luminance(hex: string) {
  const values = [1, 3, 5].map(i => {
    const channel = parseInt(hex.slice(i, i + 2), 16) / 255;
    return channel <= .04045 ? channel / 12.92 : ((channel + .055) / 1.055) ** 2.4;
  });
  return .2126 * values[0] + .7152 * values[1] + .0722 * values[2];
}

function initialVitrine(): StorefrontVitrine | undefined {
  const script = document.getElementById("initial-vitrine");
  if (!script?.textContent) return;
  try {
    const data = JSON.parse(script.textContent) as Partial<StorefrontVitrine> | null;
    if (data && validSite(data)) return data;
  } catch {
    // Use the JSON endpoint when the shell has no usable embedded settings.
  }
}

export function StorefrontVitrineProvider({ children }: { children: ReactNode }) {
  const [initial] = useState(() => localPreview() ?? initialVitrine());
  const [site, setSite] = useState<StorefrontVitrine>(initial ?? main);
  useEffect(() => {
    if (initial) return;
    const controller = new AbortController();
    fetch(api + "/storefront/vitrine", { signal: controller.signal, headers: { Accept: "application/json" } })
      .then(async response => {
        if (!response.ok || !response.headers.get("content-type")?.includes("application/json")) return;
        const data = await response.json();
        if (!controller.signal.aborted && data && validSite(data)) setSite(data);
      })
      .catch(() => undefined);
    return () => controller.abort();
  }, [initial]);
  useLayoutEffect(() => {
    const root = document.documentElement;
    const themeColor = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
    const oldThemeColor = themeColor?.content;
    const overrides = site.palette;
    const hasOverrides = Object.values(overrides ?? {}).some(value => typeof value === "string" && color.test(value));
    const active = site.theme !== "cherriva" || hasOverrides;
    if (active) {
      root.dataset.vitrineTheme = site.theme;
      const defaults = vitrineThemes[site.theme];
      const pick = (key: keyof Palette) => {
        const value = overrides?.[key];
        return value && color.test(value) ? value : defaults[key];
      };
      const primary = pick("primary");
      if (themeColor) themeColor.content = primary;
      const secondary = pick("secondary");
      const background = pick("background");
      const primaryText = luminance(primary) > .179 ? "#000000" : "#ffffff";
      const secondaryText = luminance(secondary) > .179 ? "#000000" : "#ffffff";
      const surfaceText = luminance(background) > .179 ? "#181818" : "#f7f7f7";
      Object.entries({ primary, secondary, background, "on-primary": primaryText, "on-secondary": secondaryText, "on-background": surfaceText }).forEach(([name, value]) => root.style.setProperty("--vitrine-" + name, value));
    }
    const favicon = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
    const oldIcon = favicon?.getAttribute("href");
    if (favicon && site.logo_url) favicon.href = storefrontLogo(site);
    return () => {
      delete root.dataset.vitrineTheme;
      for (const name of ["primary", "secondary", "background", "on-primary", "on-secondary", "on-background"]) {
        root.style.removeProperty("--vitrine-" + name);
      }
      if (favicon && oldIcon) favicon.href = oldIcon;
      if (themeColor && oldThemeColor !== undefined) themeColor.content = oldThemeColor;
    };
  }, [site]);
  return <VitrineContext.Provider value={site}>{children}</VitrineContext.Provider>;
}

export function useVitrine() {
  return useContext(VitrineContext);
}

export function storefrontLogo(site: StorefrontVitrine) {
  return site.logo_url && /^\/(?:catalog\/icons|vitrine-media)\/[a-zA-Z0-9._-]+$/.test(site.logo_url)
    ? api + site.logo_url
    : defaultLogo;
}

export function vitrineBrand(text: string, site: StorefrontVitrine) {
  return site.kind === "seller" ? text.replace(/چریوا|cherriva/gi, () => site.name) : text;
}

export function VitrineLogo({ width, height }: { width: number; height: number }) {
  const site = useVitrine();
  if (site.kind === "seller" && !site.logo_url) {
    return <span className="vitrine-brand-wordmark">{site.name}</span>;
  }
  return <img src={storefrontLogo(site)} alt={site.kind === "main" ? "Cherriva" : site.name} width={width} height={height} />;
}
