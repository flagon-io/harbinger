"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, type Domain } from "@/lib/api";
import { normalDomain } from "@/lib/domains";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";

// A workspace's domains' changes, for its owners: adding one, verifying it by its DNS record, and removing it. The list
// is drawn again from the API once something changes.

const domains = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/domains`;

/** Adds a domain, unverified, with the browser's Idempotency-Key, so a retry is the same domain. */
export async function addDomain(workspaceId: string, form: FormData): Promise<ActionResult> {
  const res = await api<Domain>(
    "POST",
    domains(workspaceId),
    { domain: normalDomain(String(form.get("domain") ?? "")) },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Looks the domain's record up in DNS: found, it's verified; not yet, the API says so. */
export async function verifyDomain(workspaceId: string, domainId: string, key: string): Promise<ActionResult> {
  const res = await api<Domain>(
    "POST",
    `${domains(workspaceId)}/${encodeURIComponent(domainId)}/verifications`,
    undefined,
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Lets anyone with a verified address at a verified domain join the workspace as a member without an invitation, or
 * stops it. Every owner is emailed either way.
 */
export async function setJoining(workspaceId: string, domainId: string, on: boolean): Promise<ActionResult> {
  const res = await api<Domain>("PATCH", `${domains(workspaceId)}/${encodeURIComponent(domainId)}`, {
    joining_enabled: on,
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Removes a domain: verified, it's no longer, and another workspace may verify it. */
export async function removeDomain(workspaceId: string, domainId: string): Promise<ActionResult> {
  const res = await api("DELETE", `${domains(workspaceId)}/${encodeURIComponent(domainId)}`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
