// How the console words what the API answers, and what its search asks. Kept free of Next.js, so node --test runs it
// as it is.

import { isAnyTypeId, isTypeId } from "@harbinger/config/typeid";

import type { ComplimentaryGrant, Workspace } from "./types.ts";

/** The longest search the box takes: an address or a domain is never longer. */
export const SEARCH_MAX_LENGTH = 320;

/**
 * What one search asks: people (by a user's ID or an exact address) and workspaces (by ID, slug, name or verified
 * domain), both, for a query that could be either. An ID of one type asks only for its own; an ID of another type,
 * neither; nothing typed, nothing.
 */
export function searchTargets(raw: string): { q: string; people: boolean; workspaces: boolean } {
  const q = raw.trim().slice(0, SEARCH_MAX_LENGTH);
  if (!q) return { q, people: false, workspaces: false };
  if (isTypeId("user", q)) return { q, people: true, workspaces: false };
  if (isTypeId("workspace", q)) return { q, people: false, workspaces: true };
  if (isAnyTypeId(q)) return { q, people: false, workspaces: false };
  return { q, people: true, workspaces: true };
}

/** A workspace's plan, in words: its name, its status when it isn't active, and capacity granted without a bill. */
export function planLabel(plan: Workspace["plan"]): string {
  if (!plan) return "Unlimited: this install doesn't bill";
  const id = typeof plan === "string" ? plan : plan.id;
  const name = id === "free" ? "Free" : id === "pay_as_you_go" ? "Pay as you go" : id;
  if (typeof plan === "string") return name;
  const parts = [name];
  if (plan.status && plan.status !== "active") parts.push(plan.status === "pending" ? "pending" : plan.status);
  if (plan.complimentary) {
    parts.push(plan.complimentary === "unlimited" ? "complimentary, unlimited" : "complimentary");
  }
  return parts.join(", ");
}

/** What a complimentary grant gives, in words. */
export function grantKindLabel(kind: string): string {
  if (kind === "unlimited") return "Unlimited";
  if (kind === "pay_as_you_go") return "Pay as you go, nothing billed";
  return kind.replaceAll("_", " ");
}

/** Who granted a grant: the operator's ID, or the command line, which grants without one. */
export function grantedBy(grant: Pick<ComplimentaryGrant, "granted_by_id">): string {
  return grant.granted_by_id ?? "the command line";
}

/**
 * Where a grant stands: standing (in force now), ended early, lapsed at its end, or yet to start. now is when the
 * page is drawn.
 */
export function grantState(
  grant: Pick<ComplimentaryGrant, "standing" | "starts_at" | "ends_at" | "ended_at">,
  now: Date,
): "standing" | "ended" | "lapsed" | "scheduled" {
  if (grant.standing) return "standing";
  if (grant.ended_at) return "ended";
  if (Date.parse(grant.starts_at) > now.getTime()) return "scheduled";
  return "lapsed";
}

/** A moment's day in UTC (2027-06-30): what a date field shows of a grant's end. Empty for none. */
export function utcDay(iso: string | null | undefined): string {
  if (!iso) return "";
  const t = Date.parse(iso);
  return Number.isNaN(t) ? "" : new Date(t).toISOString().slice(0, 10);
}

/** How a session was signed in, in words. */
export function signInMethod(method: string): string {
  const words: Record<string, string> = {
    password: "Password",
    code: "Emailed code",
    passkey: "Passkey",
    sso: "Single sign-on",
    oauth: "Another account",
  };
  return words[method] ?? method.replaceAll("_", " ");
}

/** A role in a workspace, or an operator's, in words. */
export function roleLabel(role: string): string {
  return role.charAt(0).toUpperCase() + role.slice(1).replaceAll("_", " ");
}

/** Who an operator is, to show: their name, or their primary address while they've given none. */
export function operatorName(operator: { name: string | null; email: string }): string {
  return operator.name || operator.email;
}

/** The operator log's filters, as its page's address carries them: an action, and since and until, each a day. */
export type LogFilters = { action: string; since: string; until: string; cursor: string };

/**
 * The operator log's filters, from the page's address: an action (operator.person, or one of its actions), and since
 * and until, each a day (2026-12-01, in UTC), both included. Anything else is left out, as if it weren't given.
 */
export function logFilters(params: Record<string, string | string[] | undefined>): LogFilters {
  const one = (name: string) => {
    const v = params[name];
    return (Array.isArray(v) ? v[0] : v)?.trim() ?? "";
  };
  const action = one("action");
  const day = (value: string) => (/^\d{4}-\d{2}-\d{2}$/.test(value) && dayStart(value) !== null ? value : "");
  return {
    action: /^[a-z][a-z_]*(\.[a-z][a-z_]*)*$/.test(action) && action.length <= 100 ? action : "",
    since: day(one("since")),
    until: day(one("until")),
    cursor: one("cursor").slice(0, 2048),
  };
}

/** The start of a day (2026-12-01) in UTC, as RFC 3339, or null for a day that isn't one. */
function dayStart(day: string, plusDays = 0): string | null {
  const t = Date.parse(`${day}T00:00:00Z`);
  if (Number.isNaN(t) || new Date(t).toISOString().slice(0, 10) !== day) return null;
  return new Date(t + plusDays * 86_400_000).toISOString().replace(".000Z", "Z");
}

/**
 * The API's query for the operator log's filters and page: only what's set, since as the start of its day and until
 * as the start of the day after it, so the day it names is included.
 */
export function logQuery(filters: LogFilters): string {
  const q = new URLSearchParams();
  if (filters.action) q.set("action", filters.action);
  const since = filters.since && dayStart(filters.since);
  const until = filters.until && dayStart(filters.until, 1);
  if (since) q.set("since", since);
  if (until) q.set("until", until);
  if (filters.cursor) q.set("cursor", filters.cursor);
  q.set("limit", "50");
  return q.toString();
}

/**
 * Millionths of a US dollar as dollars: to the cent from a dollar up, and to a hundredth of a cent below one, since a
 * month's model cost is often a few cents. 1250000 is $1.25; 2200 is $0.0022.
 */
export function costLabel(micros: number): string {
  const dollars = Math.abs(micros) / 1_000_000;
  const sign = micros < 0 ? "-" : "";
  const places = dollars > 0 && dollars < 1 ? 4 : 2;
  return `${sign}$${dollars.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: places })}`;
}

/** A part of a month's AI: its cost and its calls, and any calls whose cost isn't known. */
export function costLine(t: { calls: number; cost_micros: number; unpriced_calls: number }): string {
  const calls = (n: number) => `${n.toLocaleString("en-US")} ${n === 1 ? "call" : "calls"}`;
  const unpriced = t.unpriced_calls ? `, ${calls(t.unpriced_calls)} with no price, not counted` : "";
  return `${costLabel(t.cost_micros)} · ${calls(t.calls)}${unpriced}`;
}
