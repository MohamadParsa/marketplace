export type StaffLoginSurface = "backoffice" | "seller";
const key = "cherriva.staff-login-surface.v1";

export function readStaffLoginSurface(): StaffLoginSurface {
  try {
    return localStorage.getItem(key) === "seller" ? "seller" : "backoffice";
  } catch {
    return "backoffice";
  }
}
export function saveStaffLoginSurface(surface: StaffLoginSurface) {
  try { localStorage.setItem(key, surface); }
  catch { /* Login still works when browser storage is blocked. */ }
}
const sellerOnlyPaths = new Set(["/seller-login", "/my-stores", "/store-shipping"]);
const backofficeOnlyPaths = new Set([
  "/attributes", "/banners", "/brands", "/categories", "/commerce-settings", "/finance",
  "/finance-dashboard", "/finance-settings", "/finance-tools", "/home-cache", "/home-catalog",
  "/home-section-layout", "/home-sections", "/home-settings", "/pricing", "/product-questions",
  "/product-reviews", "/roles", "/seller-commissions", "/shipping", "/stores", "/support-tickets",
  "/users", "/wallet-operations", "/warranties",
]);

function staffSurfaceForPath(path: string): StaffLoginSurface | undefined {
  const section = "/" + (path.split("/")[1] ?? "").toLowerCase();
  if (sellerOnlyPaths.has(section)) return "seller";
  if (backofficeOnlyPaths.has(section)) return "backoffice";
}

export function initialStaffLoginSurface(path: string): StaffLoginSurface {
  return staffSurfaceForPath(path) ?? readStaffLoginSurface();
}

export async function restoreStaffSession<T>(
  path: string, preferred: StaffLoginSurface, readSession: (surface: StaffLoginSurface) => Promise<T | null>,
): Promise<T | null> {
  const required = staffSurfaceForPath(path);
  const session = await readSession(required ?? preferred);
  if (session !== null || required) return session;
  return readSession(preferred === "seller" ? "backoffice" : "seller");
}
