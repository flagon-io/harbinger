"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { type Result, api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import type { Sender, Settings, Template } from "@/lib/messaging";

// A workspace's messaging's changes, for its owners and admins: its sending settings, the addresses and numbers it
// sends from, and its templates. Each calls the API as whoever's signed in, with an Idempotency-Key (the browser's,
// from a form, kept for its retries) and, for a change, the version the form was drawn from, so a change made since
// isn't lost unseen; once something changes, the page is drawn again from the API.

const STALE = "This changed since you opened it: reload to see the latest, then make your change again.";
const MERGE_PATCH = { "Content-Type": "application/merge-patch+json" };

const path = (workspaceId: string, ...segments: string[]) =>
  ["/workspaces", workspaceId, ...segments].map(encodeURIComponent).join("/");

function key(form?: FormData): Record<string, string> {
  const header = idempotencyHeader(form?.get(IDEMPOTENCY_FIELD) ?? null);
  return "Idempotency-Key" in header ? header : { "Idempotency-Key": crypto.randomUUID() };
}

const text = (form: FormData, name: string) => String(form.get(name) ?? "").trim();
const orNull = (value: string) => (value === "" ? null : value);

function answered<T>(res: Result<T>): ActionResult {
  if (!res.ok) {
    return res.status === 412 ? { ok: false, message: STALE, requestId: res.requestId } : failure(res);
  }
  refresh();
  return { ok: true };
}

/** Changes the workspace's sending settings: its window, its time zone, its rate and its postal address. */
export async function saveSettings(workspaceId: string, version: number, form: FormData): Promise<ActionResult> {
  const rate = Number(text(form, "rate_per_minute"));
  const res = await api<Settings>(
    "PATCH",
    path(workspaceId, "messaging-settings"),
    {
      window_start: text(form, "window_start"),
      window_end: text(form, "window_end"),
      time_zone: orNull(text(form, "time_zone")),
      rate_per_minute: Number.isFinite(rate) ? rate : 0,
      postal_address: orNull(text(form, "postal_address")),
    },
    { ...MERGE_PATCH, ...key(form), "If-Match": `"${version}"` },
  );
  return answered(res);
}

/** Adds a sender, or changes one: its address and channel are fixed once it's added. */
export async function saveSender(
  workspaceId: string,
  sender: Sender | undefined,
  form: FormData,
): Promise<ActionResult> {
  const purposes = form.getAll("purposes").map(String);
  const replyTo = text(form, "reply_to");
  if (!sender) {
    const channel = text(form, "channel");
    const res = await api<Sender>(
      "POST",
      path(workspaceId, "message-senders"),
      {
        channel,
        name: text(form, "name"),
        address: text(form, "address"),
        ...(channel === "email" && replyTo ? { reply_to: replyTo } : {}),
        ...(form.get("is_default") === "on" ? { is_default: true } : {}),
        purposes,
      },
      key(form),
    );
    return answered(res);
  }
  const res = await api<Sender>(
    "PATCH",
    path(workspaceId, "message-senders", sender.id),
    {
      name: text(form, "name"),
      ...(sender.channel === "email" ? { reply_to: orNull(replyTo) } : {}),
      ...(form.get("is_default") === "on" && !sender.is_default ? { is_default: true } : {}),
      ...(sender.channel === "sms" && form.has("registration") ? { registration: text(form, "registration") } : {}),
      purposes,
    },
    { ...MERGE_PATCH, ...key(form), "If-Match": `"${sender.version}"` },
  );
  return answered(res);
}

/** Removes a sender: messages already made from it that haven't gone are blocked. */
export async function removeSender(workspaceId: string, id: string): Promise<ActionResult> {
  return answered(await api("DELETE", path(workspaceId, "message-senders", id), undefined, key()));
}

/** Adds a template, or changes one: a change to its words is a new version; its key and purpose are fixed. */
export async function saveTemplate(
  workspaceId: string,
  template: Template | undefined,
  form: FormData,
): Promise<ActionResult> {
  const words = {
    email_subject: text(form, "email_subject"),
    email_body: text(form, "email_body"),
    sms_body: text(form, "sms_body"),
  };
  const urgent = form.get("urgent") === "on";
  if (!template) {
    const res = await api<Template>(
      "POST",
      path(workspaceId, "message-templates"),
      { key: text(form, "key"), name: text(form, "name"), purpose: text(form, "purpose"), urgent, ...words },
      key(form),
    );
    return answered(res);
  }
  const res = await api<Template>(
    "PATCH",
    path(workspaceId, "message-templates", template.id),
    {
      name: text(form, "name"),
      urgent,
      email_subject: orNull(words.email_subject),
      email_body: orNull(words.email_body),
      sms_body: orNull(words.sms_body),
    },
    { ...MERGE_PATCH, ...key(form), "If-Match": `"${template.version}"` },
  );
  return answered(res);
}

/** Removes a template: messages already made from it keep what they say. */
export async function removeTemplate(workspaceId: string, id: string): Promise<ActionResult> {
  return answered(await api("DELETE", path(workspaceId, "message-templates", id), undefined, key()));
}
