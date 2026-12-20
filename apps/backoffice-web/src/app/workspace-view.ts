export type WorkspaceView = "full" | "overview" | "catalog-directory" | "none";

const standaloneSections = new Set([
  "commerce", "finance-dashboard", "finance-report", "finance-tools", "finance-settings", "seller-settlements", "seller-commissions", "gold-pricing", "home-cache", "home-section-layout",
  "profile", "shipments", "store-preparation",
  "support-tickets", "vitrines",
]);
const overviewSections = new Set([
  "", "commerce-settings", "reports", "roles", "sales-methods", "shipping",
  "product-questions", "product-reviews", "stores", "users", "wallet-operations",
]);
const directorySections = new Set(["brands", "categories", "warranties"]);

// A standalone page owns its data and uses the workspace context for session
// and permission helpers only. Legacy pages still receive their existing data.
export function workspaceView(pathname: string, surface: "backoffice" | "seller"): WorkspaceView {
  const section = pathname.split("/")[1];
  if (standaloneSections.has(section) || (section === "orders" && surface === "backoffice")) return "none";
  if (surface === "seller") return "full";
  if (overviewSections.has(section)) return "overview";
  if (directorySections.has(section)) return "catalog-directory";
  return "full";
}
