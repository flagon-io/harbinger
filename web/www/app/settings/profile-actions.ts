"use server";

import { refresh } from "next/cache";

import { api } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";

import { type ActionResult, failure } from "./_settings/action-result";

// Your profile's changes (PATCH /users/me, a merge patch: what's sent changes, what's left out stays), and starting a
// picture's upload. Each answers what happened, for the page to say; once something is changed the page is drawn
// again from the API, the sidebar's picture and name included.

const AVATARS_OFF = "Avatars aren't available right now. Try again later.";

/** Your name: 1 to 100 characters, trimmed by the API; empty removes it. */
export async function updateName(form: FormData): Promise<ActionResult> {
  const name = String(form.get("name") ?? "").trim();
  const res = await api("PATCH", "/users/me", { name: name === "" ? null : name });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Where to upload a picture to, straight from the browser: its URL and the headers to send with it, once. */
export type AvatarUpload = { id: string; upload_url: string; upload_headers: Record<string, string> };

export type StartUploadResult = { ok: true; upload: AvatarUpload } | (ActionResult & { ok: false });

/**
 * Starts a picture's upload (POST /users/me/avatars), with the browser's Idempotency-Key, so a retry is the same
 * upload. A replay is answered without the URL, which is shown once: then it's a new upload, under a new key.
 */
export async function startAvatarUpload(contentType: string, size: number, key: string): Promise<StartUploadResult> {
  const res = await api<Partial<AvatarUpload>>(
    "POST",
    "/users/me/avatars",
    { content_type: contentType, size },
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return res.status === 503 ? { ok: false, message: AVATARS_OFF, requestId: res.requestId } : failure(res);
  }
  const { id, upload_url, upload_headers } = res.data;
  if (!id || !upload_url) {
    return { ok: false, message: "That upload was started already. Choose the picture again." };
  }
  return { ok: true, upload: { id, upload_url, upload_headers: upload_headers ?? {} } };
}

/** Makes an uploaded picture your avatar; the one before is deleted. */
export async function setAvatar(id: string): Promise<ActionResult> {
  return avatar(id);
}

/** Removes your avatar: your initials are shown instead. */
export async function removeAvatar(): Promise<ActionResult> {
  return avatar(null);
}

async function avatar(id: string | null): Promise<ActionResult> {
  const res = await api("PATCH", "/users/me", { avatar_id: id });
  if (!res.ok) {
    return res.status === 503 ? { ok: false, message: AVATARS_OFF, requestId: res.requestId } : failure(res);
  }
  refresh();
  return { ok: true };
}
