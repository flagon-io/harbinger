// The security log, as the API shows it (GET /users/me/security-events, GET /workspaces/{id}/security-events), and how
// the app words it: a sentence for every action internal/securitylog records, the filters a log page takes, and its
// exports. Kept free of Next.js so node --test runs it as it is.

/**
 * Who did something: a person, an app acting for them, a workspace's own access token (acting as the workspace, with
 * no person), a workflow (acting as itself, owned by a member), an operator of the install, or none of them (the
 * installation itself).
 */
export type SecurityActor = {
  user_id: string | null;
  app_id: string | null;
  workspace_access_token_id: string | null;
  /** an operator of the install, acting as the install, never as a member */
  operator_id?: string | null;
  /** a workflow that acted as itself: no person pressed anything */
  workflow_id?: string | null;
  /** the workflow's run that acted */
  workflow_run_id?: string | null;
  /** the member who owns the workflow, whose role bounded it: they didn't act themselves */
  workflow_owner_id?: string | null;
  /**
   * the person's name, or their address while they've given none; a workspace access token's name, in its workspace's
   * log; a workflow's owner's; null for none of them, or a person whose account is gone
   */
  name: string | null;
  avatar_url: string | null;
  /** what the person acted through: the assistant, for an action it took for them on their confirmation */
  via?: "assistant" | null;
};

/** One thing an event was done to: a member's named, as who acted is. */
export type SecuritySubject = { type: string; id: string; name: string | null };

/** One entry of a log: never the client's network, which the API keeps only as a hash. */
export type SecurityEvent = {
  id: string;
  action: string;
  actor: SecurityActor;
  subjects: SecuritySubject[];
  /** the API operation the action was, by its ID, where the entry records a call of one */
  operation?: string;
  request_id: string;
  created_at: string;
};

/** Whose log a sentence is read in: a person's own (where "you" is them) or a workspace's. */
export type LogOf = { kind: "user"; userId: string } | { kind: "workspace" };

type Words = (e: SecurityEvent, log: LogOf) => string;

/** The member an event was done to, by name: "you" in their own log, "someone" when they can't be named. */
function member(e: SecurityEvent, log: LogOf, possessive = false): string {
  const s = e.subjects.find((x) => x.type === "member");
  if (s && log.kind === "user" && s.id === log.userId) {
    return possessive ? "your" : "you";
  }
  const name = s?.name ?? "someone";
  return possessive ? `${name}'s` : name;
}

/**
 * What every action says, as a sentence whose subject is the actor ("Revoked an invitation"): one entry for each
 * action internal/securitylog defines, which security-log.test.ts checks against its Go source, so a new action can't
 * be shown as its raw name.
 */
export const ACTION_SENTENCES: Readonly<Record<string, Words>> = {
  "oauth.authorization.created": () => "Authorized an app",
  "oauth.authorization.expanded": () => "Gave an app more access",
  "oauth.authorization.narrowed": () => "Gave an app less access",
  "oauth.authorization.revoked": () => "Revoked an app's access",
  "oauth.authorization.workspace_removed": (_, log) =>
    log.kind === "workspace" ? "Took this workspace from an app's access" : "Took a workspace from an app's access",
  "oauth.refresh_token.reused": () => "An app's retired token came back, so its access was revoked",
  "oauth.token.revoked": () => "Revoked an app's token",
  "account.passkey.added": () => "Added a passkey",
  "account.passkey.removed": () => "Removed a passkey",
  "account.exported": () => "Downloaded everything the account holds",
  "account.deleted": () => "Deleted the account",
  "account.sso.signed_in": () => "Signed in through single sign-on",
  "account.sso.refused": () => "Single sign-on refused a sign-in",
  "account.sso.created": () => "Made the account through single sign-on",
  "account.sessions_revoked": (e) =>
    e.subjects.some((x) => x.type === "session") ? "Signed out one of the sessions" : "Signed out every session",
  "account.locked": () => "Locked the account",
  "account.unlocked": () => "Unlocked the account",
  "operator.granted": (_, log) => (log.kind === "user" ? "Made you an operator of this install" : "Made an operator"),
  "operator.roles_changed": (_, log) =>
    log.kind === "user" ? "Changed what you may do as an operator" : "Changed an operator's roles",
  "operator.revoked": (_, log) => (log.kind === "user" ? "Ended your being an operator" : "Ended an operator"),
  "workspace.access_token.created": () => "Made a workspace access token",
  "workspace.access_token.revoked": () => "Revoked a workspace access token",
  "app.registered": () => "Registered an app",
  "app.version.published": () => "Published a version of an app",
  "app.deleted": () => "Deleted an app",
  "app.client_secret.created": () => "Made a client secret for an app",
  "app.client_secret.revoked": () => "Revoked an app's client secret",
  "installation.created": () => "Installed an app",
  "installation.requested": () => "Asked for an app to be installed",
  "installation.request_declined": () => "Declined a request for an app",
  "installation.upgrade_requested": () => "An app's new version asked for more access",
  "installation.upgraded": () => "Updated an installed app to its new version",
  "installation.suspended": () => "Suspended an installed app",
  "installation.resumed": () => "Resumed an installed app",
  "installation.removed": () => "Uninstalled an app",
  "installation.tool_called": () => "Called a tool an installed app adds",
  "workspace.invitation.created": () => "Invited someone",
  "workspace.invitation.sent": () => "Sent an invitation again",
  "workspace.invitation.revoked": () => "Revoked an invitation",
  "workspace.invitation.accepted": () => "Accepted an invitation",
  "workspace.invitation.declined": () => "Declined an invitation",
  "workspace.member.added": () => "Joined the workspace",
  "workspace.member.role_changed": (e, log) => `Changed ${member(e, log, true)} role`,
  "workspace.ownership.granted": (e, log) => `Made ${member(e, log)} an owner`,
  "workspace.member.removed": (e, log) => `Removed ${member(e, log)} from the workspace`,
  "workspace.member.left": () => "Left the workspace",
  "workspace.member.joined": () => "Joined at a verified domain, without an invitation",
  "workspace.renamed": () => "Renamed the workspace",
  "workspace.slug_changed": () => "Changed the workspace's address",
  "workspace.deleted": () => "Deleted the workspace",
  "workspace.export.requested": () => "Asked for an export of everything the workspace holds",
  "workspace.export.downloaded": () => "Downloaded an export of the workspace",
  "workspace.import.applied": () => "Imported an archive into the workspace",
  "workspace.import.undone": () => "Undid an import into the workspace",
  "workspace.plan_changed": () => "Changed the workspace's plan",
  "workspace.assistant.turned_on": () => "Turned the assistant on",
  "workspace.assistant.turned_off": () => "Turned the assistant off",
  "workspace.assistant.action_taken": (e) =>
    e.operation ? `Confirmed a change the assistant made: ${e.operation}` : "Confirmed a change the assistant made",
  "workspace.setup_plan.saved": () => "Saved the workspace's setup plan",
  "workspace.setup_plan.saved_with_assistant": () => "Saved the setup plan the assistant proposed",
  "workspace.legal_hold.placed": () => "Placed a legal hold",
  "workspace.legal_hold.released": () => "Released a legal hold",
  "workspace.ai_model.chosen": () => "Chose the model for the workspace's AI work",
  "workspace.ai_model.retired": () => "The chosen AI model retired: the plan's default applies",
  "workspace.complimentary_granted": () => "Granted the workspace capacity without payment",
  "workspace.complimentary_removed": () => "Took back the workspace's capacity without payment",
  "workspace.complimentary_changed": () => "Changed when the workspace's capacity without payment ends",
  "workspace.complimentary_lapsed": () => "The workspace's capacity without payment came to its end",
  "workspace.payment_method.added": () => "Added a payment method",
  "workspace.payment_method.removed": () => "Removed a payment method",
  "workspace.domain.added": () => "Added a domain",
  "workspace.domain.verified": () => "Verified a domain",
  "workspace.domain.removed": () => "Removed a domain",
  "workspace.domain.check_failed": () => "A check didn't find a verified domain's record",
  "workspace.domain.unverified": () => "A domain stopped being verified",
  "workspace.domain.joining_enabled": () => "Let people at a domain join on their own",
  "workspace.domain.joining_disabled": () => "Stopped people at a domain joining on their own",
  "workspace.scim.token_created": () => "Made a directory sync token",
  "workspace.scim.token_revoked": () => "Revoked a directory sync token",
  "workspace.scim.member_added": (e, log) => `Added ${member(e, log)} by directory sync`,
  "workspace.scim.member_removed": (e, log) => `Removed ${member(e, log)} by directory sync`,
  "workspace.sso.connection_saved": () => "Saved single sign-on's settings",
  "workspace.sso.connection_tested": () => "Tested single sign-on",
  "workspace.sso.connection_removed": () => "Removed single sign-on",
  "workspace.sso.required": () => "Required single sign-on",
  "workspace.token_lifetime_changed": () => "Changed the maximum token lifetime",
  "workspace.sso.unrequired": () => "Stopped requiring single sign-on",
  "workspace.sso.recovery_codes_generated": () => "Made recovery codes",
  "workspace.sso.recovery_code_used": () => "Used a recovery code",
  "workspace.role.created": () => "Made a role",
  "workspace.role.updated": () => "Changed a role",
  "workspace.role.published": () => "Published a role",
  "workspace.role.deleted": () => "Deleted a role",
  "workspace.team.created": () => "Made a team",
  "workspace.team.renamed": () => "Renamed a team",
  "workspace.team.deleted": () => "Deleted a team",
  "workspace.team.grants_changed": () => "Changed what a team grants",
  "workspace.team.parent_changed": () => "Moved a team",
  "workspace.team.member_added": (e, log) => `Added ${member(e, log)} to a team`,
  "workspace.team.member_role_changed": (e, log) => `Changed ${member(e, log, true)} role in a team`,
  "workspace.team.member_removed": (e, log) => `Removed ${member(e, log)} from a team`,
  "workspace.webhook.created": () => "Added a webhook",
  "workspace.webhook.updated": () => "Changed a webhook",
  "workspace.webhook.deleted": () => "Removed a webhook",
  "workspace.webhook.secret_rotated": () => "Rotated a webhook's secret",
  "workspace.workflow.created": () => "Made a workflow",
  "workspace.workflow.updated": () => "Changed a workflow",
  "workspace.workflow.paused": () => "Paused a workflow",
  "workspace.workflow.resumed": () => "Resumed a workflow",
  "workspace.workflow.deleted": () => "Deleted a workflow",
  "workspace.connection.connected": () => "Connected an account through a connector",
  "workspace.connection.disconnected": () => "Disconnected an account from a connector",
  "workspace.connection.contacts_imported": () => "Imported contacts through a connector",
};

/** An event in words: its action's sentence, or, for one the app doesn't know yet, its name. */
export function describe(e: SecurityEvent, log: LogOf): string {
  const words = ACTION_SENTENCES[e.action];
  return words ? words(e, log) : e.action;
}

/**
 * Who acted, by name: the person, "A workspace token" for a workspace's own access token (with its name where the log
 * knows it: its workspace's, not a person's), "A workflow" for one (with its owner's name: "A workflow of Ada
 * Lovelace's"), "An operator of this install" for one (with their name), "An app" for an
 * app alone, "Someone" for a person whose account is gone, and "Harbinger" for none of them, which is the
 * installation itself (its command line, or the payment provider's word). An action the assistant took for the person
 * says so: "Ada Lovelace, through the assistant".
 */
export function actorName(actor: SecurityActor): string {
  const who = actorOnly(actor);
  return actor.via === "assistant" ? `${who}, through the assistant` : who;
}

function actorOnly(actor: SecurityActor): string {
  if (actor.workflow_id) return actor.name ? `A workflow of ${actor.name}'s` : "A workflow";
  if (actor.workspace_access_token_id) return actor.name ? `A workspace token: ${actor.name}` : "A workspace token";
  if (actor.operator_id) {
    return actor.name ? `An operator of this install: ${actor.name}` : "An operator of this install";
  }
  if (actor.name) return actor.name;
  if (actor.user_id) return "Someone";
  if (actor.app_id) return "An app";
  return "Harbinger";
}

/** The areas a log can be narrowed to, by the start of their actions: what the filter suggests. */
export const ACTION_AREAS: readonly { prefix: string; label: string }[] = [
  { prefix: "app", label: "Registered apps" },
  { prefix: "installation", label: "Installed apps" },
  { prefix: "oauth", label: "Apps and their tokens" },
  { prefix: "workspace.access_token", label: "Access tokens" },
  { prefix: "workspace.domain", label: "Domains" },
  { prefix: "workspace.export", label: "Exports" },
  { prefix: "workspace.import", label: "Imports" },
  { prefix: "workspace.invitation", label: "Invitations" },
  { prefix: "workspace.member", label: "Members" },
  { prefix: "workspace.ownership", label: "Ownership" },
  { prefix: "workspace.payment_method", label: "Payment methods" },
  { prefix: "workspace.scim", label: "Directory sync" },
  { prefix: "workspace.sso", label: "Single sign-on" },
  { prefix: "workspace.team", label: "Teams" },
  { prefix: "workspace.webhook", label: "Webhooks" },
  { prefix: "workspace.workflow", label: "Workflows" },
];

/** An action, or the start of one at a dot, as the API takes it. */
const ACTION = /^[a-z][a-z_]*(\.[a-z][a-z_]*)*$/;
const DATE = /^\d{4}-\d{2}-\d{2}$/;

/** What a log page is narrowed by, from its address: each is "" when it isn't given. */
export type LogFilter = { action: string; from: string; to: string };

/** A filter's problem, by the field it's in, for the form to show. */
export type FilterProblems = Partial<Record<keyof LogFilter, string>>;

function one(value: string | string[] | undefined): string {
  return typeof value === "string" ? value.trim() : "";
}

/** A log page's filter, from its query (?action=&from=&to=), and what's wrong with it, if anything. */
export function readFilter(query: Record<string, string | string[] | undefined>): {
  filter: LogFilter;
  problems: FilterProblems;
} {
  const filter = { action: one(query.action).toLowerCase(), from: one(query.from), to: one(query.to) };
  const problems: FilterProblems = {};
  if (filter.action && (filter.action.length > 100 || !ACTION.test(filter.action))) {
    problems.action = "Use an action's name, or the start of one, such as workspace.member.";
  }
  for (const field of ["from", "to"] as const) {
    if (filter[field] && !validDate(filter[field])) {
      problems[field] = "Use a date, as YYYY-MM-DD.";
    }
  }
  if (!problems.from && !problems.to && filter.from && filter.to && filter.from > filter.to) {
    problems.to = "Use a date on or after the first.";
  }
  return { filter, problems };
}

function validDate(day: string): boolean {
  return DATE.test(day) && new Date(`${day}T00:00:00Z`).toISOString().startsWith(day);
}

/** Whether a filter narrows anything. */
export function filtered(f: LogFilter): boolean {
  return f.action !== "" || f.from !== "" || f.to !== "";
}

/**
 * The API's query for a filter, and a page of it: from the start of `from` to the end of `to`, each a day in UTC, so a
 * page's address names the same moments however late it's opened, and the API's cursor stays good for it.
 */
export function apiQuery(f: LogFilter, more: { cursor?: string; limit?: number } = {}): string {
  const q = new URLSearchParams();
  if (f.action) q.set("action", f.action);
  if (f.from) q.set("since", `${f.from}T00:00:00Z`);
  if (f.to) {
    const end = new Date(`${f.to}T00:00:00Z`);
    end.setUTCDate(end.getUTCDate() + 1);
    q.set("until", end.toISOString().replace(".000Z", "Z"));
  }
  if (more.cursor) q.set("cursor", more.cursor);
  if (more.limit) q.set("limit", String(more.limit));
  const s = q.toString();
  return s ? `?${s}` : "";
}

/** A log page's own address, with its filter and, for a later page, its cursor. */
export function pageHref(base: string, f: LogFilter, cursor?: string): string {
  const q = new URLSearchParams();
  if (f.action) q.set("action", f.action);
  if (f.from) q.set("from", f.from);
  if (f.to) q.set("to", f.to);
  if (cursor) q.set("cursor", cursor);
  const s = q.toString();
  return s ? `${base}?${s}` : base;
}

const UNITS: readonly [unit: Intl.RelativeTimeFormatUnit, ms: number][] = [
  ["year", 365 * 86_400_000],
  ["month", 30 * 86_400_000],
  ["week", 7 * 86_400_000],
  ["day", 86_400_000],
  ["hour", 3_600_000],
  ["minute", 60_000],
];

const relative = new Intl.RelativeTimeFormat("en", { numeric: "auto" });

/**
 * How long before now something happened, in the largest whole unit ("3 minutes ago", "yesterday"), or "just now"
 * within the minute. The same wherever it's said, so the server says it; the exact moment is the title's.
 */
export function ago(at: string, now: number): string {
  const age = now - new Date(at).getTime();
  for (const [unit, ms] of UNITS) {
    if (age >= ms) {
      return relative.format(-Math.floor(age / ms), unit);
    }
  }
  return "just now";
}

/** The most an export holds: the newest this many events matching the filter. */
export const EXPORT_LIMIT = 10_000;

/** The formats a log exports in. */
export type ExportFormat = "json" | "csv";

/** An export's file name: whose log, and the day it was made. */
export function exportName(of: string, format: ExportFormat, now: number): string {
  return `${of}-security-log-${new Date(now).toISOString().slice(0, 10)}.${format}`;
}

const CSV_COLUMNS = [
  "id",
  "created_at",
  "action",
  "description",
  "actor_name",
  "actor_user_id",
  "actor_app_id",
  "actor_workspace_access_token_id",
  "actor_operator_id",
  "actor_workflow_id",
  "actor_workflow_run_id",
  "actor_workflow_owner_id",
  "actor_via",
  "operation",
  "subjects",
  "request_id",
] as const;

/**
 * A cell, quoted when it must be, and kept from being read as a formula by a spreadsheet: a name someone chose can
 * start with = or +, and a cell starting so is prefixed with ', so it's read as text (CSV injection).
 */
function cell(value: string): string {
  const safe = /^[=+\-@\t\r]/.test(value) ? `'${value}` : value;
  return /[",\r\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
}

/** Events as CSV, a header row and one row each, every one in words as the page shows it. */
export function toCSV(events: readonly SecurityEvent[], log: LogOf): string {
  const rows = events.map((e) => [
    e.id,
    e.created_at,
    e.action,
    describe(e, log),
    actorName(e.actor),
    e.actor.user_id ?? "",
    e.actor.app_id ?? "",
    e.actor.workspace_access_token_id ?? "",
    e.actor.operator_id ?? "",
    e.actor.workflow_id ?? "",
    e.actor.workflow_run_id ?? "",
    e.actor.workflow_owner_id ?? "",
    e.actor.via ?? "",
    e.operation ?? "",
    e.subjects.map((s) => `${s.type}:${s.id}`).join(" "),
    e.request_id,
  ]);
  return [CSV_COLUMNS as readonly string[], ...rows].map((r) => r.map(cell).join(",")).join("\r\n") + "\r\n";
}
