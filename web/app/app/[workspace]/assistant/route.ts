import type { NextRequest } from "next/server";

import { api, apiStream, workspaceBySlug } from "@/lib/api";
import { type Conversation, MAX_MESSAGE, type Purpose, sameOrigin } from "@/lib/assistant";
import { isTypeId } from "@harbinger/config/typeid";

// The assistant's reply, as it's written (docs/engineering/assistant.md#a-turn): the chat (AssistantChat) posts the
// person's message here, and the app, the API's backend for the browser, sends it to the API with the session's token
// and passes the reply's server-sent events back as they come. Without a conversation yet, it starts one first, and
// says which, as the stream's first event (conversation), so the next message goes on in it: the panel's, or the
// onboarding interview when the chat says so (purpose), which the API keeps to the workspace's owners and admins.
//
// Only the app's own pages may post here: a request from another site (Sec-Fetch-Site, else Origin) is 403, and its
// body must be JSON, which no other site's form can send without asking first.
export async function POST(req: NextRequest, { params }: RouteContext<"/[workspace]/assistant">) {
  if (!sameOrigin(req.headers) || !req.headers.get("Content-Type")?.startsWith("application/json")) {
    return problem(403, "This request isn't allowed.");
  }
  let input: { conversation_id?: unknown; text?: unknown; purpose?: unknown; page?: unknown };
  try {
    input = await req.json();
  } catch {
    return problem(400, "The message isn't readable.");
  }
  const text = typeof input.text === "string" ? input.text.trim() : "";
  if (text === "" || text.length > MAX_MESSAGE) {
    return problem(422, `A message is 1 to ${MAX_MESSAGE} characters.`);
  }
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return problem(workspace.status === 404 ? 404 : 502, workspace.error.message);
  }
  const base = `/workspaces/${workspace.data.id}/conversations`;

  let conversationId = typeof input.conversation_id === "string" ? input.conversation_id : null;
  let started: string | null = null;
  if (conversationId !== null && !isTypeId("conv", conversationId)) {
    return problem(404, "There's no such conversation.");
  }
  if (conversationId === null) {
    const purpose: Purpose = input.purpose === "onboarding" ? "onboarding" : "assistant";
    const made = await api<Conversation>("POST", base, { purpose });
    if (!made.ok) {
      return problem(made.status || 502, made.error.message);
    }
    conversationId = started = made.data.id;
  }

  // The page the person is on, so "this" means what's on it: only a path after the workspace's slug, as the API takes.
  const page = typeof input.page === "string" && /^[A-Za-z0-9_./-]{0,300}$/.test(input.page) ? input.page : "";
  const res = await apiStream(
    `${base}/${conversationId}/messages`,
    page === "" ? { text } : { text, page },
    req.signal,
  );
  if (res === null) {
    return problem(502, "We couldn't reach Harbinger just now. Try again in a moment.");
  }
  if (!res.ok || !res.body) {
    let message = "Something went wrong on our side. Try again in a moment.";
    try {
      message = ((await res.json()) as { message?: string }).message ?? message;
    } catch {
      // not JSON: the general message
    }
    return problem(res.status, message, res.headers.get("Retry-After"));
  }
  const body =
    started === null
      ? res.body
      : res.body.pipeThrough(prefixed(`event: conversation\ndata: ${JSON.stringify({ id: started })}\n\n`));
  return new Response(body, {
    status: 200,
    headers: {
      "Content-Type": "text/event-stream; charset=utf-8",
      "Cache-Control": "no-store",
      "X-Accel-Buffering": "no",
    },
  });
}

/** A stream with an event of the app's own before the API's. */
function prefixed(first: string): TransformStream<Uint8Array, Uint8Array> {
  return new TransformStream({
    start(controller) {
      controller.enqueue(new TextEncoder().encode(first));
    },
  });
}

/** An answer the chat shows as it is: the API's error shape, and Retry-After when there's a wait. */
function problem(status: number, message: string, retryAfter?: string | null): Response {
  const headers: Record<string, string> = { "Content-Type": "application/json", "Cache-Control": "no-store" };
  if (retryAfter) {
    headers["Retry-After"] = retryAfter;
  }
  return new Response(JSON.stringify({ message }), { status, headers });
}
