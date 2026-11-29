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
export function initialStaffLoginSurface(path: string): StaffLoginSurface {
  return path === "/seller-login" || path === "/my-stores" ? "seller" : readStaffLoginSurface();
}
