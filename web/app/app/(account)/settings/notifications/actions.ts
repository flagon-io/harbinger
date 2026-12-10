"use server";

import { refresh } from "next/cache";

import { api } from "@/lib/api";

import { type ActionResult, failure } from "../_settings/action-result";

// Where your notifications go, and which reach you. Each is a change to your settings alone, made at once; the page
// is drawn again from the API (refresh), so what it shows is what's kept.

const SETTINGS = "/users/me/notification-settings";

async function change(method: string, path: string, body?: unknown): Promise<ActionResult> {
  const res = await api(method, path, body);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Your default address for notifications: one of your verified addresses, or null for your primary. */
export async function setDefaultAddress(emailId: string | null): Promise<ActionResult> {
  return change("PATCH", SETTINGS, { email_id: emailId });
}

/** Where one workspace's notifications go: one of your verified addresses, or null for your default. */
export async function routeWorkspace(workspaceId: string, emailId: string | null): Promise<ActionResult> {
  const path = `${SETTINGS}/workspaces/${encodeURIComponent(workspaceId)}`;
  return emailId === null ? change("DELETE", path) : change("PUT", path, { email_id: emailId });
}

/** Whether a category of notification reaches you by email. One that always does can't be turned off. */
export async function setCategoryEmail(categoryId: string, email: boolean): Promise<ActionResult> {
  return change("PATCH", `${SETTINGS}/categories/${encodeURIComponent(categoryId)}`, { email });
}
