import { useEffect, useLayoutEffect, useState } from "react";

const storageKey = "cherriva.panel.appearance";
const systemQuery = "(prefers-color-scheme: dark)";

export type PanelAppearance = "light" | "dark" | "system";

export const panelAppearanceOptions = [
  { value: "light", label: "روشن" },
  { value: "dark", label: "تیره" },
  { value: "system", label: "مطابق دستگاه" },
] as const;

function readAppearance(value: string | null): PanelAppearance {
  return value === "dark" || value === "light" ? value : "system";
}

export function usePanelAppearance() {
  const [preference, setPreference] = useState<PanelAppearance>(() => {
    try {
      return readAppearance(window.localStorage.getItem(storageKey));
    } catch {
      return "system";
    }
  });
  const [systemDark, setSystemDark] = useState(() => window.matchMedia(systemQuery).matches);
  const mode = preference === "system" ? (systemDark ? "dark" : "light") : preference;

  useEffect(() => {
    const media = window.matchMedia(systemQuery);
    function syncSystem() {
      setSystemDark(media.matches);
    }
    function syncPreference(event: StorageEvent) {
      if (event.key === null || event.key === storageKey) {
        setPreference(readAppearance(event.newValue));
      }
    }
    syncSystem();
    media.addEventListener("change", syncSystem);
    window.addEventListener("storage", syncPreference);
    return () => {
      media.removeEventListener("change", syncSystem);
      window.removeEventListener("storage", syncPreference);
    };
  }, []);

  useLayoutEffect(() => {
    document.documentElement.dataset.panelAppearance = mode;
  }, [mode]);

  function selectAppearance(next: PanelAppearance) {
    setPreference(next);
    try {
      window.localStorage.setItem(storageKey, next);
    } catch {
      // The preference still applies in this tab when storage is disabled.
    }
  }

  return { preference, mode, selectAppearance };
}
