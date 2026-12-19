import { useEffect, useRef } from "react";

const source = "https://zibal.ir/trust/scripts/zibal-trust-v5.js?id=1eZ0GrlWbJCfHQTqnd52GA";
const integrity = "sha384-jXlaiy/Bsd7yaQjn3w/hIjhgGbG6mfLE0aGbMpoIhJHqO/wcm70+ZPHftRioLPF9";

export function ZibalSeal() {
  const container = useRef<HTMLDivElement>(null);
  const allowed = window.location.protocol === "https:" &&
    ["cherriva.ir", "www.cherriva.ir"].includes(window.location.hostname);

  useEffect(() => {
    const target = container.current;
    if (!target) return;
    const script = document.createElement("script");
    script.src = source;
    script.integrity = integrity;
    script.crossOrigin = "anonymous";
    script.type = "text/javascript";
    target.appendChild(script);
    return () => target.replaceChildren();
  }, [allowed]);

  return allowed ? <div id="zibal" ref={container} role="group" aria-label="نشان اعتماد زیبال" /> : null;
}
