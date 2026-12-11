// What an operator may do from the console, and how each is asked of the API: every action, anything that changes
// something, is confirmed with the operator's key first (docs/engineering/operators.md#confirming-each-action). The
// console asks the API for a challenge naming the action's method, path and body (POST /operator/confirmations), the
// key signs it in the browser, and the action goes with Harbinger-Confirmation, its body byte for byte what the
// confirmation named. The browser only ever names an action by its kind and its arguments: the request itself is made
// here, on the server, so no page can ask for a path the console doesn't offer. Kept free of Next.js, so node --test
// runs it as it is.

import { type IdPrefix, isTypeId } from "@harbinger/config/typeid";

/** An operator's roles: each a set of operator operations. An admin may do everything. */
export type Role = "support" | "billing" | "admin";

/** Whether roles may do what needs one of need: admin always; otherwise one of the roles named. */
export function can(roles: readonly string[], need: readonly Role[]): boolean {
  return roles.includes("admin") || need.some((role) => roles.includes(role));
}

/** What each part of the console needs, as the API's operations say: support reads people, billing workspaces too. */
export const access = {
  search: ["support"],
  person: ["support"],
  workspace: ["support", "billing"],
  /** A workspace's complimentary capacity, and every grant before it, is billing's. */
  complimentary: ["billing"],
  /** What AI costs, each workspace's and across the install, is billing's: usage. */
  aiCosts: ["billing"],
  /** Every operator reads the operator log: an admin everyone's, anyone else their own. */
  operatorLog: ["support", "billing"],
} as const satisfies Record<string, readonly Role[]>;

/** The actions the console offers, each by its kind: a person's, then a workspace's complimentary capacity's. */
export type ActionKind =
  | "revoke-sessions"
  | "revoke-session"
  | "lock"
  | "unlock"
  | "grant-complimentary"
  | "change-complimentary-end"
  | "end-complimentary";

type PersonActionKind = "revoke-sessions" | "revoke-session" | "lock" | "unlock";
type GrantActionKind = "grant-complimentary" | "change-complimentary-end" | "end-complimentary";

/** What a complimentary grant gives: Pay as you go's capacity with nothing billed, or no limits at all. */
export type GrantKind = "pay_as_you_go" | "unlimited";

/** The kinds of grant, in the order the console offers them. */
export const grantKinds: readonly GrantKind[] = ["unlimited", "pay_as_you_go"];

/**
 * What an action is given: whose account (userId) and which session, or which workspace (workspaceId) and which of
 * its grants; for a grant, its kind and when it ends (endsAt: a day, 2027-06-30, or a time in RFC 3339; empty or null
 * for no end); and always the operator's reason.
 */
export type ActionArgs = {
  userId?: string;
  sessionId?: string;
  workspaceId?: string;
  grantId?: string;
  grantKind?: string;
  endsAt?: string | null;
  reason: string;
};

/** An action as the API takes it. contentType is set where the body isn't plain JSON: a change is a merge patch. */
export type ActionRequest = {
  method: "POST" | "PATCH" | "DELETE";
  path: string;
  body: Record<string, unknown>;
  contentType?: "application/merge-patch+json";
};

/** What's wrong with an action's arguments, and which field of its form it's about. */
export type ActionError = { error: string; field: "reason" | "kind" | "ends_at" };

/** The longest reason the console sends: what was asked for and why, never a case's whole history. */
export const REASON_MAX_LENGTH = 500;

/**
 * Who may take each action: locking and revoking sessions are support's, unlocking an admin's alone, and granting,
 * changing or ending complimentary capacity billing's.
 */
export const actionRoles: Record<ActionKind, readonly Role[]> = {
  "revoke-sessions": ["support"],
  "revoke-session": ["support"],
  lock: ["support"],
  unlock: [],
  "grant-complimentary": ["billing"],
  "change-complimentary-end": ["billing"],
  "end-complimentary": ["billing"],
};

/** A complimentary grant's ID's prefix, as the API gives them out (grant_…). */
const grantPrefix = "compgrant" satisfies IdPrefix;

/** Whether value is a day, 2027-06-30, that's on the calendar. */
function isDay(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const t = Date.parse(`${value}T00:00:00Z`);
  return !Number.isNaN(t) && new Date(t).toISOString().slice(0, 10) === value;
}

/** A moment in RFC 3339, in UTC, to the second: how the console writes a grant's end. */
export function utcSecond(moment: Date): string {
  return moment.toISOString().replace(/\.\d{3}Z$/, "Z");
}

/**
 * When a grant ends, as the API takes it: a day as its start in UTC (2027-06-30 is 2027-06-30T00:00:00Z, as the
 * command takes --until), a time in RFC 3339 as UTC to the second, or null for no end; undefined for anything else.
 */
export function endsAtValue(raw: string | null | undefined): string | null | undefined {
  const value = (raw ?? "").trim();
  if (!value) return null;
  if (isDay(value)) return `${value}T00:00:00Z`;
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:Z|[+-]\d{2}:\d{2})$/i.test(value)) return undefined;
  const t = Date.parse(value);
  if (Number.isNaN(t) || !isDay(value.slice(0, 10))) return undefined;
  return utcSecond(new Date(t));
}

/**
 * The request an action makes, or what's wrong with its arguments: an ID of the wrong type, no reason, or a grant's
 * kind or end that isn't one. Every one carries the operator's reason, trimmed, which the operator log keeps. The same
 * arguments make the same request, so the confirmation and the action name the same body.
 */
export function actionRequest(kind: ActionKind, args: ActionArgs): ActionRequest | ActionError {
  const reason = args.reason.trim();
  if (!reason) {
    return { error: "Say why: the operator log keeps it.", field: "reason" };
  }
  if (reason.length > REASON_MAX_LENGTH) {
    return { error: `Keep the reason to ${REASON_MAX_LENGTH} characters.`, field: "reason" };
  }
  switch (kind) {
    case "revoke-sessions":
    case "revoke-session":
    case "lock":
    case "unlock":
      return personRequest(kind, args, reason);
    case "grant-complimentary":
    case "change-complimentary-end":
    case "end-complimentary":
      return grantRequest(kind, args, reason);
  }
}

function personRequest(kind: PersonActionKind, args: ActionArgs, reason: string): ActionRequest | ActionError {
  if (!args.userId || !isTypeId("user", args.userId)) {
    return { error: "That isn't a person's ID.", field: "reason" };
  }
  const person = `/operator/people/${args.userId}`;
  const body = { reason };
  switch (kind) {
    case "revoke-sessions":
      return { method: "DELETE", path: `${person}/sessions`, body };
    case "revoke-session":
      if (!args.sessionId || !isTypeId("session", args.sessionId)) {
        return { error: "That isn't a session's ID.", field: "reason" };
      }
      return { method: "DELETE", path: `${person}/sessions/${args.sessionId}`, body };
    case "lock":
      return { method: "POST", path: `${person}/locks`, body };
    case "unlock":
      return { method: "DELETE", path: `${person}/locks/current`, body };
  }
}

/**
 * A grant's actions: granting (POST, which ends any grant standing), and changing a grant's end or ending it now
 * (PATCH, a merge patch of its end and the reason). Ending it now is a change of its end to the moment asked.
 */
function grantRequest(kind: GrantActionKind, args: ActionArgs, reason: string): ActionRequest | ActionError {
  if (!args.workspaceId || !isTypeId("workspace", args.workspaceId)) {
    return { error: "That isn't a workspace's ID.", field: "reason" };
  }
  const endsAt = endsAtValue(args.endsAt);
  if (endsAt === undefined) {
    return { error: "Give the end as a date, or leave it empty for none.", field: "ends_at" };
  }
  const grants = `/operator/workspaces/${args.workspaceId}/complimentary-grants`;
  if (kind === "grant-complimentary") {
    const grantKind = grantKinds.find((k) => k === args.grantKind);
    if (!grantKind) {
      return { error: "Choose what it gives.", field: "kind" };
    }
    return {
      method: "POST",
      path: grants,
      body: endsAt ? { kind: grantKind, reason, ends_at: endsAt } : { kind: grantKind, reason },
    };
  }
  if (!args.grantId || !isTypeId(grantPrefix, args.grantId)) {
    return { error: "That isn't a grant's ID.", field: "reason" };
  }
  if (kind === "end-complimentary" && !endsAt) {
    return { error: "Say when it ends.", field: "ends_at" };
  }
  return {
    method: "PATCH",
    path: `${grants}/${args.grantId}`,
    body: { ends_at: endsAt, reason },
    contentType: "application/merge-patch+json",
  };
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

/**
 * The headers an action is sent with: its confirmation, and its body's media type where it isn't plain JSON (the API
 * client sends JSON's otherwise).
 */
export function actionHeaders(
  request: ActionRequest,
  confirmationId: string,
  credential: Record<string, unknown>,
): Record<string, string> {
  const headers: Record<string, string> = {
    [confirmationHeaderName]: confirmationHeader(confirmationId, credential),
  };
  if (request.contentType) headers["Content-Type"] = request.contentType;
  return headers;
}

/**
 * What a grant action's form gives it, from the dialog's fields: the kind chosen, and its end, a day or none. Ending a
 * grant now takes the moment the operator asked, once, so the confirmation and the action name the same end.
 */
export function grantFormArgs(
  kind: ActionKind,
  form: { get(name: string): unknown },
  now: Date,
): Pick<ActionArgs, "grantKind" | "endsAt"> {
  const text = (name: string) => {
    const v = form.get(name);
    return typeof v === "string" ? v : "";
  };
  switch (kind) {
    case "grant-complimentary":
      return { grantKind: text("kind"), endsAt: text("ends_on") || null };
    case "change-complimentary-end":
      return { endsAt: text("ends_on") || null };
    case "end-complimentary":
      return { endsAt: utcSecond(now) };
    default:
      return {};
  }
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
  "grant-complimentary": {
    label: "Grant capacity",
    title: "Grant complimentary capacity?",
    confirm: "Grant",
    done: "The workspace's capacity is granted",
  },
  "change-complimentary-end": {
    label: "Change end",
    title: "Change when it ends?",
    confirm: "Change end",
    done: "The grant's end is changed",
  },
  "end-complimentary": {
    label: "End now",
    title: "End this grant now?",
    confirm: "End grant",
    done: "The grant is ended",
  },
};
