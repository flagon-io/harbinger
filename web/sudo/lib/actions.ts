// What an operator may do from the console, and how each is asked of the API: every action, anything that changes
// something, is confirmed with the operator's key first (docs/engineering/operators.md#confirming-each-action). The
// console asks the API for a challenge naming the action's method, path and body (POST /operator/confirmations), the
// key signs it in the browser, and the action goes with Harbinger-Confirmation, its body byte for byte what the
// confirmation named. The browser only ever names an action by its kind and its arguments: the request itself is made
// here, on the server, so no page can ask for a path the console doesn't offer. Kept free of Next.js, so node --test
// runs it as it is.

import { isTypeId } from "@harbinger/config/typeid";

/** An operator's roles: each a set of operator operations. An admin may do everything. */
export type Role = "support" | "billing" | "admin";

/** Whether roles may do what needs one of need: admin always; otherwise one of the roles named. */
export function can(roles: readonly string[], need: readonly Role[]): boolean {
  return roles.includes("admin") || need.some((role) => roles.includes(role));
}

/** What each part of the console needs: reading people and workspaces is support's, as the API's operations say. */
export const access = {
  search: ["support"],
  person: ["support"],
  workspace: ["support"],
  /** Every operator reads the operator log: an admin everyone's, anyone else their own. */
  operatorLog: ["support", "billing"],
} as const satisfies Record<string, readonly Role[]>;

/** The actions the console offers, each by its kind. */
export type ActionKind = "revoke-sessions" | "revoke-session" | "lock" | "unlock";

/** What an action is given: whose account, which session for one, and the operator's reason. */
export type ActionArgs = { userId: string; sessionId?: string; reason: string };

/** An action as the API takes it. */
export type ActionRequest = { method: "POST" | "DELETE"; path: string; body: { reason: string } };

/** The longest reason the console sends: what was asked for and why, never a case's whole history. */
export const REASON_MAX_LENGTH = 500;

/** Who may take each action: locking and revoking sessions are support's, unlocking an admin's alone. */
export const actionRoles: Record<ActionKind, readonly Role[]> = {
  "revoke-sessions": ["support"],
  "revoke-session": ["support"],
  lock: ["support"],
  unlock: [],
};

/**
 * The request an action makes, or an error saying what's wrong with its arguments: an ID of the wrong type, or no
 * reason. Every one carries the operator's reason, trimmed, which the operator log keeps.
 */
export function actionRequest(kind: ActionKind, args: ActionArgs): ActionRequest | { error: string } {
  if (!isTypeId("user", args.userId)) {
    return { error: "That isn't a person's ID." };
  }
  const reason = args.reason.trim();
  if (!reason) {
    return { error: "Say why: the operator log keeps it." };
  }
  if (reason.length > REASON_MAX_LENGTH) {
    return { error: `Keep the reason to ${REASON_MAX_LENGTH} characters.` };
  }
  const person = `/operator/people/${args.userId}`;
  const body = { reason };
  switch (kind) {
    case "revoke-sessions":
      return { method: "DELETE", path: `${person}/sessions`, body };
    case "revoke-session":
      if (!args.sessionId || !isTypeId("session", args.sessionId)) {
        return { error: "That isn't a session's ID." };
      }
      return { method: "DELETE", path: `${person}/sessions/${args.sessionId}`, body };
    case "lock":
      return { method: "POST", path: `${person}/locks`, body };
    case "unlock":
      return { method: "DELETE", path: `${person}/locks/current`, body };
  }
}

/**
 * The body an action is sent with, as text: the one serialization of it, used for both the confirmation and the
 * action, so the API's digest of each is the same.
 */
export function actionBody(request: ActionRequest): string {
  return JSON.stringify(request.body);
}

/** What POST /operator/confirmations is asked: the action's method, its path and its body. */
export function confirmationRequest(request: ActionRequest): { method: string; path: string; body: unknown } {
  return { method: request.method, path: request.path, body: JSON.parse(actionBody(request)) };
}

/** The header an action's confirmation travels in. */
export const confirmationHeaderName = "Harbinger-Confirmation";

/**
 * Harbinger-Confirmation's value: base64url, unpadded, of {"id": the confirmation's ID, "credential": the key's
 * answer, as PublicKeyCredential.toJSON() gives it}, its text in UTF-8.
 */
export function confirmationHeader(id: string, credential: Record<string, unknown>): string {
  const bytes = new TextEncoder().encode(JSON.stringify({ id, credential }));
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

/** What each action says once it's done, and what its button and dialog call it. */
export const actionWords: Record<ActionKind, { label: string; title: string; done: string; confirm: string }> = {
  "revoke-sessions": {
    label: "Revoke all sessions",
    title: "Revoke every session of theirs?",
    confirm: "Revoke all",
    done: "Every session of theirs is revoked",
  },
  "revoke-session": {
    label: "Revoke",
    title: "Revoke this session?",
    confirm: "Revoke session",
    done: "The session is revoked",
  },
  lock: {
    label: "Lock account",
    title: "Lock this account?",
    confirm: "Lock account",
    done: "The account is locked",
  },
  unlock: {
    label: "Unlock account",
    title: "Unlock this account?",
    confirm: "Unlock account",
    done: "The account is unlocked",
  },
};
