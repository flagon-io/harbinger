"use server";

import { redirect } from "next/navigation";

import { api } from "@/lib/api";
import { type Territory, type TerritoryBody, territoriesPath } from "@/lib/routing";

import {
  type WriteResult,
  writeFailure,
  writeHeaders,
} from "@/app/[workspace]/(workspace)/(field-service)/_routes/write-result";

// A workspace's territories' changes: making one, changing it, and deleting it. Every member may; the API decides.
// Each write is made as an offline client makes it: a new territory with the ID the browser made, every write with an
// Idempotency-Key, and every change with If-Match, the version the page showed, so a change to what's changed since
// is refused (412), never made over it. Each goes back to the territories once it's done.

/** Makes a territory from the body the form built, with the browser's ID and key. */
export async function createTerritory(
  slug: string,
  workspaceId: string,
  body: TerritoryBody,
  key: string,
): Promise<WriteResult> {
  const res = await api<Territory>("POST", territoriesPath(workspaceId), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/territories`);
}

/** Changes what's different of a territory (a merge patch), against the version shown. */
export async function updateTerritory(
  slug: string,
  workspaceId: string,
  territoryId: string,
  version: number,
  patch: Record<string, unknown>,
  key: string,
): Promise<WriteResult> {
  const res = await api<Territory>("PATCH", territoriesPath(workspaceId, territoryId), patch, {
    "Content-Type": "application/merge-patch+json",
    ...writeHeaders(key, version),
  });
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/territories`);
}

/** Deletes a territory, against the version shown. Its plans stay, as they were made. */
export async function deleteTerritory(
  slug: string,
  workspaceId: string,
  territoryId: string,
  version: number,
): Promise<WriteResult> {
  const res = await api(
    "DELETE",
    territoriesPath(workspaceId, territoryId),
    undefined,
    writeHeaders(undefined, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/territories`);
}
