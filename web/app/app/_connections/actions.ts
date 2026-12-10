"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { type ActivityEntry, type ConnectionTest, type ContactImport, ownerOf } from "@/lib/connections";
import { startConnection } from "@/lib/connections-flow";
import { idempotencyHeader } from "@/lib/forms";

// What a person does with a connection, from either settings page that lists them (a member's connected accounts, a
// workspace's integrations): connect or reconnect, test, sync now, read its activity, import contacts, disconnect. The
// API decides who may do what; the page is drawn again from it once something changes.

const connection = (workspaceId: string, id: string) =>
  `/workspaces/${encodeURIComponent(workspaceId)}/connections/${encodeURIComponent(id)}`;

export type ConnectResult = { ok: true; url: string } | (ActionResult & { ok: false });

/**
 * Starts connecting (or reconnecting): where to send the browser, the provider's consent page, which the button goes
 * to with a whole page load (a redirect from here is followed by the router, which never loads a route handler such
 * as the callback a test provider answers straight back to); what went wrong, otherwise.
 */
export async function connect(form: FormData): Promise<ConnectResult> {
  const res = await startConnection({
    workspaceId: String(form.get("workspace_id") ?? ""),
    connector: String(form.get("connector") ?? ""),
    owner: ownerOf(form.get("owner")),
    returnTo: String(form.get("return_to") ?? ""),
    connectionId: String(form.get("connection_id") ?? "") || undefined,
  });
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, url: res.data };
}

export type TestResult = { ok: true; test: ConnectionTest } | (ActionResult & { ok: false });

/** Runs the connection's test now: every step, in words. */
export async function testConnection(workspaceId: string, id: string): Promise<TestResult> {
  const res = await api<ConnectionTest>("POST", `${connection(workspaceId, id)}/tests`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true, test: res.data };
}

/** Reads the calendar's changes now, rather than at its next turn. */
export async function syncConnection(workspaceId: string, id: string): Promise<ActionResult> {
  const res = await api("POST", `${connection(workspaceId, id)}/syncs`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

export type ActivityResult = { ok: true; activity: ActivityEntry[] } | (ActionResult & { ok: false });

/** The connection's recent activity, newest first. */
export async function connectionActivity(workspaceId: string, id: string): Promise<ActivityResult> {
  const res = await api<ActivityEntry[]>("GET", `${connection(workspaceId, id)}/activities`);
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, activity: res.data };
}

/** Disconnects it, as the version the page shows: changed since, it's refused, to look again. */
export async function disconnect(workspaceId: string, id: string, version: number): Promise<ActionResult> {
  const res = await api("DELETE", connection(workspaceId, id), undefined, { "If-Match": `"${version}"` });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

export type ImportResult = { ok: true; result: ContactImport } | (ActionResult & { ok: false });

/** Previews importing the account's contacts (dryRun), or imports them, with the browser's Idempotency-Key. */
export async function importContacts(
  workspaceId: string,
  id: string,
  dryRun: boolean,
  key: string,
): Promise<ImportResult> {
  const res = await api<ContactImport>(
    "POST",
    `${connection(workspaceId, id)}/contact-imports`,
    { dry_run: dryRun },
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  if (!dryRun) {
    refresh();
  }
  return { ok: true, result: res.data };
}
