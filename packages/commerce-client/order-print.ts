export interface OrderPrintResponse { html: string }

export async function openOrderPrint(load: () => Promise<OrderPrintResponse>): Promise<void> {
  const view = window.open("", "_blank");
  if (!view) throw new Error("مرورگر پنجرهٔ چاپ را مسدود کرده است. اجازهٔ باز شدن پنجره را بدهید و دوباره تلاش کنید.");
  view.opener = null;
  view.document.title = "آماده‌سازی چاپ | چریوا";
  view.document.body.dir = "rtl";
  view.document.body.textContent = "در حال آماده‌سازی نسخهٔ چاپ…";
  try {
    const { html } = await load();
    if (view.closed) return;
    view.document.open();
    view.document.write(html);
    view.document.close();
    for (const logo of view.document.querySelectorAll<HTMLImageElement>("[data-print-logo]")) {
      logo.src = new URL("/brand/cherriva-wordmark.svg", window.location.origin).href;
    }
    const formatDate = new Intl.DateTimeFormat("fa-IR-u-ca-persian", {
      dateStyle: "long", timeStyle: "short", timeZone: "Asia/Tehran",
    });
    for (const element of view.document.querySelectorAll<HTMLTimeElement>("time[datetime]")) {
      const date = new Date(element.dateTime);
      if (Number.isFinite(date.getTime())) element.textContent = formatDate.format(date);
    }
    view.document.getElementById("print-order")?.addEventListener("click", async () => {
      await Promise.all(Array.from(view.document.images, image => image.decode().catch(() => undefined)));
      if (view.closed) return;
      const label = view.document.querySelector<HTMLElement>("[data-print-height-mm]");
      const sizeError = view.document.getElementById("print-size-error");
      if (label && sizeError) {
        const heightInPixels = Number(label.dataset.printHeightMm) * 96 / 25.4;
        if (label.getBoundingClientRect().height > heightInPixels) label.classList.add("postal-tight");
        sizeError.hidden = label.getBoundingClientRect().height <= heightInPixels;
        if (!sizeError.hidden) return;
      }
      view.print();
    });
  } catch (error) {
    if (!view.closed) view.close();
    throw error;
  }
}
