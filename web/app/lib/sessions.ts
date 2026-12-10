// A person's sessions, as the API shows them (GET /sessions), and how the app words them. Kept free of Next.js so
// node --test runs it as it is.

import { SESSION_LIFETIME } from "./session.ts";

/** One of the signed-in person's sessions: never its token. */
export type UserSession = {
  id: string;
  method: SignInMethod;
  is_current: boolean;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
};

/**
 * How a session was started: by password, by a code emailed to the address, through a workspace's single sign-on, or by
 * one of an owner's recovery codes for a workspace that requires it.
 */
export type SignInMethod = "password" | "email_code" | "sso" | "recovery_code";

const SIGN_IN_METHODS: Readonly<Record<SignInMethod, string>> = {
  password: "Password",
  email_code: "Emailed code",
  sso: "Single sign-on",
  recovery_code: "Recovery code",
};

/** How a session was started, in words. */
export function signInMethod(method: SignInMethod): string {
  return SIGN_IN_METHODS[method];
}

/** When a session ends however much it's used: SESSION_LIFETIME after its sign-in. */
export function endsAtLatest(createdAt: string): string {
  return new Date(new Date(createdAt).getTime() + SESSION_LIFETIME * 1000).toISOString();
}
