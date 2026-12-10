"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import type { Delivery, NewWebhook, RotatedSecret, Webhook } from "@/lib/webhooks";

// A workspace's webhooks' changes, for its owners and admins: adding one, changing it, rotating its secret, pinging
// it, redelivering an event and removing it. Each calls the API as whoever's signed in; once something changes, the
// page is drawn again from the API.

const webhooks = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/webhooks`;
const webhook = (workspaceId: string, id: string) => `${webhooks(workspaceId)}/${encodeURIComponent(id)}`;

export type CreateWebhookResult = { ok: true; webhook: NewWebhook } | (ActionResult & { ok: false });

/** Adds a webhook, with the browser's Idempotency-Key, so a retry is the same webhook: its secret comes back once. */
export async function createWebhook(workspaceId: string, form: FormData): Promise<CreateWebhookResult> {
  const res = await api<NewWebhook>(
    "POST",
    webhooks(workspaceId),
    {
      url: String(form.get("url") ?? "").trim(),
      description: String(form.get("description") ?? "").trim(),
      active: form.get("active") === "on",
      event_types: form.getAll("event_types").map(String),
    },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, webhook: res.data };
}

/** Changes a webhook's URL, what it's for, and whether it's on. */
export async function updateWebhook(workspaceId: string, id: string, form: FormData): Promise<ActionResult> {
  const res = await api<Webhook>("PATCH", webhook(workspaceId, id), {
    url: String(form.get("url") ?? "").trim(),
    description: String(form.get("description") ?? "").trim(),
    active: form.get("active") === "on",
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

export type RotateResult = { ok: true; rotated: RotatedSecret } | (ActionResult & { ok: false });

/** Makes the webhook a new secret: the one before keeps signing beside it for a day. */
export async function rotateSecret(workspaceId: string, id: string, key: string): Promise<RotateResult> {
  const res = await api<RotatedSecret>(
    "POST",
    `${webhook(workspaceId, id)}/secrets`,
    undefined,
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, rotated: res.data };
}

export type PingResult = { ok: true; delivery: Delivery } | (ActionResult & { ok: false });

/** Sends the webhook a ping now: its delivery, pending until its first try is in (pingDelivery). */
export async function pingWebhook(workspaceId: string, id: string, key: string): Promise<PingResult> {
  const res = await api<Delivery>("POST", `${webhook(workspaceId, id)}/pings`, undefined, idempotencyHeader(key));
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, delivery: res.data };
}

/** A ping's delivery as it stands, asked again until its first try is in; then the deliveries are drawn again. */
export async function pingDelivery(workspaceId: string, id: string, deliveryId: string): Promise<PingResult> {
  const res = await api<Delivery>("GET", `${webhook(workspaceId, id)}/deliveries/${encodeURIComponent(deliveryId)}`);
  if (!res.ok) {
    return failure(res);
  }
  if (res.data.last_attempt) {
    refresh();
  }
  return { ok: true, delivery: res.data };
}

/** Sends a delivery's event to the webhook again. */
export async function redeliver(
  workspaceId: string,
  id: string,
  deliveryId: string,
  key: string,
): Promise<ActionResult> {
  const res = await api<Delivery>(
    "POST",
    `${webhook(workspaceId, id)}/deliveries/${encodeURIComponent(deliveryId)}/redeliveries`,
    undefined,
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Removes a webhook, with its secrets and deliveries. */
export async function removeWebhook(workspaceId: string, id: string): Promise<ActionResult> {
  const res = await api("DELETE", webhook(workspaceId, id));
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true };
}
