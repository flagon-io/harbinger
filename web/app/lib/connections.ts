// Connections to other systems (the connectors service): a member's own accounts, linked in each workspace, and the
// workspace's integrations. What the API answers for them, and how the settings pages show it, from the connectors'
// registry alone: the connect flow's binding cookie and notice, the Test's steps, health in words. Kept free of Next.js
// so node --test runs it as it is.

import type { ConnectionStep, StepStatus } from "./connection-checks.ts";

/** What a connector does, as its registry entry declares it. */
export type Capability = "calendar" | "contacts";

/** Whose a connection is: a member's own (connected accounts), or the workspace's (integrations). */
export type Owner = "member" | "workspace";

/** What a business keeps a connected system for, in the order a page groups connectors by, each with its heading. */
export const categories = [
  ["calendar", "Calendars"],
  ["contacts", "Contacts"],
  ["payments", "Payments"],
  ["cards", "Corporate cards and spend"],
  ["banking", "Banking"],
  ["accounting", "Accounting"],
  ["payroll", "Payroll and HR"],
  ["communication", "Messaging and calls"],
  ["email", "Email and marketing"],
  ["signatures", "E-signature"],
  ["files", "Files and storage"],
  ["maps", "Maps"],
  ["developer", "Developer tools"],
  ["support", "Support"],
  ["commerce", "Commerce"],
  ["tax", "Tax"],
] as const;

/** A connector's category. */
export type Category = (typeof categories)[number][0];

/** connectors grouped by category, in categories' order, each group in the registry's order; empty groups left out. */
export function byCategory(
  connectors: Connector[],
): { category: Category; heading: string; connectors: Connector[] }[] {
  return categories
    .map(([category, heading]) => ({
      category,
      heading,
      connectors: connectors.filter((c) => c.category === category),
    }))
    .filter((g) => g.connectors.length > 0);
}

/** A connector the server has (GET /workspaces/{id}/connectors): an entry in its registry. */
export type Connector = {
  slug: string;
  name: string;
  /** none: a planned connector, not built yet */
  provider: "google" | "microsoft" | "test" | "none";
  category: Category;
  /** planned and not built yet: listed so a workspace sees what's coming, never connectable */
  planned: boolean;
  capabilities: Capability[];
  /** whose its connections may be */
  owners: Owner[];
  description: string;
  publisher: string;
  asks: string[];
  /** false: it can't be connected on this server until its operator sets it up; `unavailable` says why */
  available: boolean;
  /** why it can't be connected, and the settings that make it available (names, never values); null when available */
  unavailable: Unavailable | null;
  /** a test connector: a built-in fake provider, everything it brings in made-up test data */
  test: boolean;
};

/** The connectors owner may link, in the registry's order: a page lists these, with nothing written for one. */
export function linkableBy(connectors: Connector[], owner: Owner): Connector[] {
  return connectors.filter((c) => c.owners.includes(owner));
}

/** A form's owner, if it's one: anything else is left out, for the API to decide. */
export function ownerOf(value: unknown): Owner | undefined {
  return value === "member" || value === "workspace" ? value : undefined;
}

/** Why a connector can't be connected on this server, as the API says it for the app and the AI alike. */
export type Unavailable = { reason: string; note: string; settings: string[] };

/**
 * A connector's unavailability in a sentence or two, for whoever's using the app: a planned one's note ("Coming soon.
 * Harbinger doesn't connect to … yet"), or that this server hasn't set it up. The operator's settings the API names
 * stay out of it: they're the operator's to set, from the self-hosting guide, never a workspace's to read.
 */
export function unavailableWords(u: Unavailable, planned: boolean): string {
  return planned ? `${u.reason}. ${u.note}` : `${u.reason}. Whoever runs this server can set it up.`;
}

/** A connection's test, step by step (POST .../connections/{id}/tests, and a connection's last_test). */
export type ConnectionTest = {
  at: string;
  passed: boolean;
  summary: string;
  steps: { step: string; title: string; status: StepStatus; message: string; fix?: string }[];
};

/** How a connection stands. */
export type Health = "working" | "failing" | "reconnect" | "disconnected";

/** A connection (GET /workspaces/{id}/connections). Never a token. */
export type Connection = {
  id: string;
  connector: string;
  connector_name: string;
  capabilities: Capability[];
  owner: Owner;
  user_id: string | null;
  connected_by: string;
  account_email: string;
  scopes: string[];
  health: Health;
  last_success_at: string | null;
  last_synced_at: string | null;
  /** For a calendar its provider tells us about as it changes: until when. */
  notified_until: string | null;
  last_error: string | null;
  last_error_at: string | null;
  last_test: ConnectionTest | null;
  version: number;
  created_at: string;
  updated_at: string;
};

/** One thing a connection did (GET .../connections/{id}/activities). */
export type ActivityEntry = {
  id: string;
  at: string;
  kind: "connect" | "test" | "sync" | "push" | "import" | "disconnect";
  outcome: "succeeded" | "failed";
  summary: string;
  duration_ms: number;
};

/** A contacts import, or its preview (POST .../connections/{id}/contact-imports). */
export type ContactImport = {
  dry_run: boolean;
  test: boolean;
  available: boolean;
  read: number;
  importable: number;
  skipped_empty: number;
  skipped_duplicates: number;
  created: number;
  matched: number;
  sample: { name: string; email: string; phone: string; company: string }[];
  message: string;
};

/** What the API answers on starting a connection (POST .../connection-requests). */
export type ConnectionRequest = {
  authorize_url: string;
  binding: string;
  connection_id: string;
  expires_at: string;
};

/** Where every provider sends the browser back: the app's own route, which hands the code to the API. */
export const CALLBACK_PATH = "/connections/callback";

/** The cookie the binding is kept in while the person is at the provider: only the callback reads it. */
export const BINDING_COOKIE = "hb_connection_binding";

/** The cookie the callback's outcome is kept in, for the page it goes back to, a minute at most. */
export const NOTICE_COOKIE = "hb_connection_notice";

/** How long the API waits for the person to come back: the binding lasts as long. */
export const CONNECT_LIFETIME = 10 * 60;

/** The binding's cookie: the browser's alone, sent only to the callback, for as long as the request lasts. */
export function bindingCookie(maxAge = CONNECT_LIFETIME) {
  return { httpOnly: true, secure: true, sameSite: "lax" as const, path: CALLBACK_PATH, maxAge };
}

/** The connection a browser started: the binding to send back, and the page it started from. */
export type Started = { binding: string; returnTo: string };

export function bindingValue(s: Started): string {
  return JSON.stringify(s);
}

export function readBinding(value: string | undefined): Started | null {
  if (!value) {
    return null;
  }
  try {
    const s = JSON.parse(value) as Partial<Started>;
    return typeof s.binding === "string" && s.binding !== ""
      ? { binding: s.binding, returnTo: safeReturn(s.returnTo) }
      : null;
  } catch {
    return null;
  }
}

/** The notice's cookie: for the next page, wherever it is. */
export function noticeCookie(maxAge = 60) {
  return { httpOnly: true, secure: true, sameSite: "lax" as const, path: "/", maxAge };
}

/** What the callback came to, for the page it returns to: connected, or why not. */
export type Notice = { ok: boolean; message: string };

export function noticeValue(n: Notice): string {
  return JSON.stringify(n);
}

export function readNotice(value: string | undefined): Notice | null {
  if (!value) {
    return null;
  }
  try {
    const n = JSON.parse(value) as Partial<Notice>;
    return typeof n.ok === "boolean" && typeof n.message === "string" ? { ok: n.ok, message: n.message } : null;
  } catch {
    return null;
  }
}

/** The workspace a state names: its TypeID, before the first ".", or null for anything else. */
export function workspaceOfState(state: string): string | null {
  const id = state.split(".")[0];
  return /^workspace_[0-9a-z]{26}$/.test(id) ? id : null;
}

/** A path to come back to within the app, or the fallback: never another site. */
export function safeReturn(path: string | null | undefined, fallback = "/settings/connected-accounts"): string {
  return path && path.startsWith("/") && !path.startsWith("//") && !path.startsWith("/\\") ? path : fallback;
}

/** The message for a provider's refusal (error=...), in our words: never its own. */
export function providerRefusal(error: string): string {
  return error === "access_denied"
    ? "You didn't allow the connection, so nothing was connected. Connect again whenever you're ready."
    : "The other system didn't finish connecting. Try connecting again.";
}

/** Coming back with nothing to finish: no binding, or no code. */
export const CONNECT_EXPIRED = "That sign-in took too long, or was already used. Start connecting again.";

/** A test's steps, as every settings page shows a connection's. */
export function testSteps(test: ConnectionTest): ConnectionStep[] {
  return test.steps.map((s) => ({ id: s.step, title: s.title, status: s.status, message: s.message, fix: s.fix }));
}

/** How a connection stands, in a word for its badge. */
export function healthLabel(h: Health): string {
  switch (h) {
    case "working":
      return "Working";
    case "failing":
      return "Failing";
    case "reconnect":
      return "Needs reconnecting";
    default:
      return "Disconnected";
  }
}

/** What disconnecting says it does: a provider that can't revoke one app's access is said so. */
export function disconnectWords(c: Pick<Connector, "provider" | "name"> | undefined): string {
  if (c?.provider === "microsoft") {
    return (
      "Harbinger forgets its access and stops syncing. Microsoft has no way for us to end its access ourselves: " +
      "also remove Harbinger from your Microsoft account's apps."
    );
  }
  return "Harbinger ends its access at the other system, forgets it, and stops syncing. You can connect it again later.";
}

/** An activity entry's kind, as a word. */
export function activityKind(kind: ActivityEntry["kind"]): string {
  return {
    connect: "Connected",
    test: "Test",
    sync: "Sync",
    push: "Write",
    import: "Import",
    disconnect: "Disconnected",
  }[kind];
}
