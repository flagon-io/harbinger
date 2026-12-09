// A person's sessions, as the API shows them (GET /sessions), and how the app words them. Kept free of Next.js so
// node --test runs it as it is.

import { SESSION_LIFETIME } from "./session.ts";

/** One of the signed-in person's sessions: never its token. */
export type UserSession = {
  id: string;
  method: "password" | "email_code";
  is_current: boolean;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
};

/** How a session was started, in words. */
export function signInMethod(method: UserSession["method"]): string {
  return method === "email_code" ? "Emailed code" : "Password";
}

/** When a session ends however much it's used: SESSION_LIFETIME after its sign-in. */
export function endsAtLatest(createdAt: string): string {
  return new Date(new Date(createdAt).getTime() + SESSION_LIFETIME * 1000).toISOString();
}
