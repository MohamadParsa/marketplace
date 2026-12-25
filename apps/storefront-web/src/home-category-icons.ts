const categoryIcons = new Map([
  ["/category/mobile", "mobile"],
  ["/category/headphone", "earbuds"],
  ["/category/earbuds", "earbuds"],
  ["/category/bluetooth-handsfree", "earbuds"],
  ["/category/mobile-accessories", "power-bank"],
  ["/category/smart-watch", "smartwatch"],
  ["/category/smartwatch", "smartwatch"],
  ["/category/memory-and-storage", "storage"],
  ["/category/gold", "jewelry"],
]);

export function homeCategoryIcon(href: string, configured?: string) {
  if (configured && configured !== "bag") return configured;
  try {
    const link = new URL(href, window.location.origin);
    if (link.origin === window.location.origin) {
      return categoryIcons.get(link.pathname.replace(/\/$/, "")) ?? configured ?? "bag";
    }
  } catch {
    return configured || "bag";
  }
  return configured || "bag";
}
