import { createContext, useContext, useEffect, useState } from "react";
import { apiBase } from "./commerce";

type PurchaseAccess = { allowed: boolean; message: string };

export const PurchaseAccessContext = createContext<PurchaseAccess | null>(null);

export function usePurchaseAccess() {
  return useContext(PurchaseAccessContext);
}

export function usePurchaseAccessStatus(enabled: boolean, token: string) {
  const [state, setState] = useState<{ token: string; access: PurchaseAccess }>();

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    let pending: AbortController | undefined;

    async function refresh() {
      if (document.visibilityState === "hidden" || pending) return;
      const request = new AbortController();
      pending = request;
      const timeout = setTimeout(() => request.abort(), 8_000);
      try {
        const response = await fetch(apiBase + "/storefront/commerce/purchase-access", {
          cache: "no-store",
          headers: token ? { Authorization: "Bearer " + token } : {},
          signal: request.signal,
        });
        if (!response.ok) return;
        const access = await response.json();
        if (active && typeof access.allowed === "boolean" && typeof access.message === "string")
          setState({ token, access });
      } catch {
        // The server checks every purchase mutation even when status polling fails.
      } finally {
        clearTimeout(timeout);
        pending = undefined;
      }
    }

    void refresh();
    const interval = setInterval(refresh, 30_000);
    addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      active = false;
      pending?.abort();
      clearInterval(interval);
      removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [enabled, token]);

  return enabled && state?.token === token ? state.access : null;
}
