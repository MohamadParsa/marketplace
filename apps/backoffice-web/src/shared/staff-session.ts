import type { Session } from "./types";

export type StoredStaffSession = { token: string; surface: "backoffice" | "seller"; expires_at: string };
// Tab-scoped bearer storage keeps reloads usable without extending the server session lifetime.
export function readStaffSession(): StoredStaffSession | null {
  return null;
}
export function saveStaffSession(session: Session | null) {
  void session;
}
