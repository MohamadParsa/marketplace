// Opt-in diagnostics for local browser baselines. Only aggregate load metrics are exposed.
export function startLocalPerformance() {
  if (import.meta.env.VITE_CHERRIVA_LOCAL_PREVIEW !== "true" || location.hash !== "#growth-metrics" ||
      !["localhost", "127.0.0.1"].includes(location.hostname)) return;
  let lcp: number | null = null;
  let cls = 0;
  let sessionValue = 0;
  let sessionStart = 0;
  let precedingShift = 0;
  const observers: PerformanceObserver[] = [];
  function observe(type: string, receive: (entries: PerformanceEntry[]) => void) {
    if (!PerformanceObserver.supportedEntryTypes.includes(type)) return;
    const observer = new PerformanceObserver(batch => receive(batch.getEntries()));
    observer.observe({ type, buffered: true });
    observers.push(observer);
  }
  observe("largest-contentful-paint", entries => {
    const last = entries[entries.length - 1];
    if (last) lcp = Math.round(last.startTime);
  });
  observe("layout-shift", entries => {
    for (const shift of entries as (PerformanceEntry & { value: number; hadRecentInput: boolean })[]) {
      if (shift.hadRecentInput) continue;
      if (!sessionStart || shift.startTime - precedingShift >= 1000 || shift.startTime - sessionStart >= 5000) {
        sessionValue = 0;
        sessionStart = shift.startTime;
      }
      sessionValue += shift.value;
      precedingShift = shift.startTime;
      cls = Math.max(cls, sessionValue);
    }
  });
  let lastResources = 0;
  let quietChecks = 0;
  const interval = window.setInterval(() => {
    const nav = performance.getEntriesByType("navigation")[0] as PerformanceNavigationTiming | undefined;
    const resources = performance.getEntriesByType("resource") as PerformanceResourceTiming[];
    quietChecks = resources.length === lastResources ? quietChecks + 1 : 0;
    lastResources = resources.length;
    if ((!nav?.loadEventEnd || quietChecks < 4 || performance.now() < 1400) && performance.now() < 15000) return;
    window.clearInterval(interval);
    for (const observer of observers) observer.disconnect();
    const totals = (filter: (entry: PerformanceResourceTiming) => boolean) =>
      resources.filter(filter).reduce((sum, entry) => sum + entry.transferSize, 0);
    const output = document.createElement("pre");
    output.id = "growth-test-result";
    output.hidden = true;
    output.textContent = JSON.stringify({
      ttfb: nav ? Math.round(nav.responseStart) : null,
      domReady: nav ? Math.round(nav.domContentLoadedEventEnd) : null,
      lcp, cls: Number(cls.toFixed(4)),
      requests: resources.length + 1,
      bytes: (nav?.transferSize ?? 0) + totals(() => true),
      jsBytes: totals(entry => entry.initiatorType === "script" || /\.js(?:$|\?)/.test(entry.name)),
      imageBytes: totals(entry => entry.initiatorType === "img" || entry.initiatorType === "image"),
      clientWidth: document.documentElement.clientWidth,
      contentWidth: document.documentElement.scrollWidth,
    });
    document.body.append(output);
  }, 250);
}
