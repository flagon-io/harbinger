import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { api, type Result } from "@/lib/api";
import type { Invoice } from "@/lib/invoicing";
import { noSuch } from "@/lib/result";

// What the Invoicing app's pages ask the API for: its paths, and the invoice a page's address names, asked once a
// request.

const workspacePath = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/** The API's path for something in the workspace: invoices, and one of them and what's under it, and the like. */
export function apiPath(workspaceId: string, ...segments: string[]): string {
  return [workspacePath(workspaceId), ...segments.map(encodeURIComponent)].join("/");
}

/**
 * The invoice a page's address names (GET /workspaces/{id}/invoices/{invoiceId}), once a request. An ID that isn't an
 * invoice's is a 404 without asking, as one that doesn't exist, where the API would refuse it with 422.
 */
export const invoiceAt = cache((workspaceId: string, invoiceId: string): Promise<Result<Invoice>> =>
  isTypeId(idPrefixes.invoice, invoiceId)
    ? api<Invoice>("GET", apiPath(workspaceId, "invoices", invoiceId))
    : Promise.resolve(noSuch<Invoice>()),
);

/** Today, in UTC, as the API's dates are written: "2026-12-10". */
export function todayOf(ms: number): string {
  return new Date(ms).toISOString().slice(0, 10);
}
