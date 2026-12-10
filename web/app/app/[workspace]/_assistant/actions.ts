"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { AIPolicy, Conversation, ConversationMessages, Proposal, Purpose } from "@/lib/assistant";

// The assistant's own calls, besides the reply's stream (../assistant/route.ts): the conversation a chat opens on, and
// the workspace's switch for it. The API decides who may: only the person's own conversations are theirs to read, and
// only the workspace's owners turn the assistant on or off.

const base = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/**
 * The person's latest conversation in the workspace for purpose, with its messages, or null for none (or none readable
 * now): the panel opens on its own, the onboarding interview on its own.
 */
export async function latestConversation(
  workspaceId: string,
  purpose: Purpose = "assistant",
): Promise<ConversationMessages | null> {
  const list = await api<Conversation[]>("GET", `${base(workspaceId)}/conversations?limit=25`);
  const latest = list.ok ? list.data.find((c) => c.purpose === purpose) : undefined;
  if (!latest) {
    return null;
  }
  const res = await api<ConversationMessages>(
    "GET",
    `${base(workspaceId)}/conversations/${encodeURIComponent(latest.id)}`,
  );
  return res.ok ? res.data : null;
}

/**
 * The person's answer to a change the assistant proposed: confirm makes it, as them, decline leaves things be. The API
 * checks it's theirs to decide, and their role again; the page is refreshed so what changed shows.
 */
export async function decideProposal(
  workspaceId: string,
  conversationId: string,
  proposalId: string,
  decision: "confirm" | "decline",
): Promise<{ ok: true; proposal: Proposal } | (ActionResult & { ok: false })> {
  const res = await api<Proposal>(
    "POST",
    `${base(workspaceId)}/conversations/${encodeURIComponent(conversationId)}/proposals/${encodeURIComponent(proposalId)}/decisions`,
    { decision },
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true, proposal: res.data };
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

/**
 * Chooses the model for the workspace's metered AI work: a role, one model as provider:id, or "" for the plan's
 * default. Its owners alone, and only what the installation offers, which the API decides.
 */
export async function setModelChoice(workspaceId: string, choice: string): Promise<ActionResult> {
  const res = await api<AIPolicy>("PUT", `${base(workspaceId)}/ai-policy`, { model_choice: choice });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
