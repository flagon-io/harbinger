"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { Place } from "@/lib/jobs";
import { type Delivery, type Quote, type QuoteBody, quotePath, quotesPath } from "@/lib/quotes";

import { type WriteResult, writeFailure, writeHeaders } from "../_quotes/write-result";

// The Quotes app's changes to a workspace's quotes: making a draft and changing it, deleting it, sending it (a link
// for the customer to sign at), revising one that's out or answered, and voiding one. Every member may, for now; the
// API decides. Each write is made as an offline client makes it: a new quote with the ID the browser made, every write
// with an Idempotency-Key, and every change with If-Match, the version the page showed, so a change to what's changed
// since is refused (412), never made over it. The page is drawn again from the API once something changes.

/** A customer's places, the first 100, for the form to offer once the customer's chosen. */
export async function customerPlaces(
  workspaceId: string,
  customerId: string,
): Promise<{ ok: true; places: Place[] } | (ActionResult & { ok: false })> {
  const res = await api<Place[]>(
    "GET",
    `/workspaces/${encodeURIComponent(workspaceId)}/customers/${encodeURIComponent(customerId)}/places?limit=100`,
  );
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, places: res.data };
}

/** Makes a draft from the body the form built, with the browser's ID and key, then goes to its page. */
export async function createQuote(
  slug: string,
  workspaceId: string,
  body: QuoteBody,
  key: string,
): Promise<WriteResult> {
  const res = await api<Quote>("POST", quotesPath(workspaceId), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/quotes/${res.data.id}`);
}

/** Changes what's different of a draft (a merge patch), against the version shown, then goes back to its page. */
export async function updateQuote(
  slug: string,
  workspaceId: string,
  quoteId: string,
  version: number,
  patch: Record<string, unknown>,
  key: string,
): Promise<WriteResult> {
  const res = await api<Quote>("PATCH", quotesPath(workspaceId, quoteId), patch, {
    "Content-Type": "application/merge-patch+json",
    ...writeHeaders(key, version),
  });
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/quotes/${quoteId}`);
}

/** Deletes a draft; back to the list. */
export async function deleteQuote(
  slug: string,
  workspaceId: string,
  quoteId: string,
  version: number,
): Promise<WriteResult> {
  const res = await api("DELETE", quotesPath(workspaceId, quoteId), undefined, writeHeaders(undefined, version));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/quotes`);
}

/**
 * Sends a quote, or sends it again: the API makes a new link for the customer, stopping any earlier one, and answers
 * it this once. To an email address when one's given, though email isn't delivered yet (delivered is false): whoever
 * sends it shares the link themselves.
 */
export async function sendQuote(
  workspaceId: string,
  quoteId: string,
  version: number,
  email: string,
  key: string,
): Promise<(WriteResult & { ok: false }) | { ok: true; link: string; delivered: boolean }> {
  const to = email.trim();
  if (to !== "" && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(to)) {
    return { ok: false, message: "Check the fields marked.", errors: { email: "Enter an email address, or none." } };
  }
  const res = await api<Delivery>(
    "POST",
    quotePath(workspaceId, quoteId, "deliveries"),
    to === "" ? {} : { email: to },
    writeHeaders(key, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true, link: res.data.link, delivered: res.data.delivered };
}

/** Revises a quote that's out, declined or expired: a new draft in its place, whose page it goes on to. */
export async function reviseQuote(
  slug: string,
  workspaceId: string,
  quoteId: string,
  version: number,
  key: string,
): Promise<WriteResult> {
  const res = await api<Quote>("POST", quotePath(workspaceId, quoteId, "revisions"), {}, writeHeaders(key, version));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/quotes/${res.data.id}`);
}

/** Voids a quote that's out, declined or expired, saying why: its link stops working. */
export async function voidQuote(
  workspaceId: string,
  quoteId: string,
  version: number,
  reason: string,
  key: string,
): Promise<WriteResult> {
  const why = reason.trim();
  if (why === "") {
    return { ok: false, message: "Check the fields marked.", errors: { reason: "Say why it's void." } };
  }
  const res = await api<Quote>(
    "POST",
    quotePath(workspaceId, quoteId, "status-changes"),
    { status: "void", reason: why },
    writeHeaders(key, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}
