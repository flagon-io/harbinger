"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { AIPolicy, Conversation, ConversationMessages } from "@/lib/assistant";

// The assistant's own calls, besides the reply's stream (../assistant/route.ts): the conversation a chat opens on, and
// the workspace's switch for it. The API decides who may: only the person's own conversations are theirs to read, and
// only the workspace's owners turn the assistant on or off.

const base = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/** The person's latest conversation in the workspace, with its messages, or null for none (or none readable now). */
export async function latestConversation(workspaceId: string): Promise<ConversationMessages | null> {
  const list = await api<Conversation[]>("GET", `${base(workspaceId)}/conversations?limit=1`);
  const latest = list.ok ? list.data[0] : undefined;
  if (!latest) {
    return null;
  }
  const res = await api<ConversationMessages>(
    "GET",
    `${base(workspaceId)}/conversations/${encodeURIComponent(latest.id)}`,
  );
  return res.ok ? res.data : null;
}

/** Turns the assistant on or off for everyone in the workspace: its owners alone. */
export async function setAssistantEnabled(workspaceId: string, enabled: boolean): Promise<ActionResult> {
  const res = await api<AIPolicy>("PUT", `${base(workspaceId)}/ai-policy`, { assistant_enabled: enabled });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
