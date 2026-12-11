"use client";

import { CheckIcon, SendIcon, SquarePenIcon, TriangleAlertIcon, XIcon } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { type KeyboardEvent, type Ref, useEffect, useId, useReducer, useRef, useState } from "react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Message, MessageContent } from "@harbinger/ui/components/ui/message";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import {
  type ChatMessage,
  chatReducer,
  emptyChat,
  linkHref,
  MAX_MESSAGE,
  pageOf,
  parseEvents,
  PENDING_REPLY,
  type Proposal,
  type ProposedAction,
  type Purpose,
} from "@/lib/assistant";
import { PlanItems } from "@/app/_setup/plan-items";
import { planItems } from "@/lib/setup-plan";

import { decideProposal, latestConversation } from "./actions";

/**
 * What the person may ask first: in the interview, to begin; otherwise by role, owners and admins setting the
 * workspace up, members their own account.
 */
function suggestions(role: "owner" | "admin" | "member", purpose: Purpose): string[] {
  if (purpose === "onboarding") {
    return ["Let's start", "What can Harbinger do?"];
  }
  return role === "member"
    ? ["What's up?", "What can I do in this workspace?", "How do I change my notifications?"]
    : ["What's up?", "What should I set up first?", "How do I invite my team?"];
}

/**
 * The assistant's chat (docs/engineering/assistant.md#the-panel): the panel's, in a sheet, and the onboarding
 * interview's, in its page, one component. It opens on the person's latest conversation for its purpose; a new one
 * starts with their next message after New conversation. A question from the command palette (request) is sent as
 * the first message of a new conversation, once the chat has loaded and anything it was writing has finished.
 *
 * The conversation is a log (role="log"), so a screen reader announces each message as it's added; while a reply is
 * being written the log is busy (aria-busy), so its text is read once it's finished, never word by word.
 */
export function AssistantChat({
  slug,
  workspaceId,
  role,
  purpose = "assistant",
  inputRef,
  request,
  onRequestTaken,
  className,
}: {
  slug: string;
  workspaceId: string;
  role: "owner" | "admin" | "member";
  /** onboarding, for the interview a new workspace starts with; the panel's otherwise */
  purpose?: Purpose;
  inputRef?: Ref<HTMLTextAreaElement>;
  /** A question from the command palette, to send as a new conversation. */
  request?: { id: number; text: string } | null;
  /** Called once request is sent, with its id. */
  onRequestTaken?: (id: number) => void;
  className?: string;
}) {
  const [state, dispatch] = useReducer(chatReducer, emptyChat);
  const [draft, setDraft] = useState("");
  const [loaded, setLoaded] = useState(false);
  const [loadFailed, setLoadFailed] = useState(false);
  const end = useRef<HTMLDivElement>(null);
  const label = useId();
  const pathname = usePathname();

  useEffect(() => {
    let current = true;
    latestConversation(workspaceId, purpose).then(
      (conversation) => {
        if (current) {
          dispatch({ type: "loaded", conversation });
          setLoaded(true);
        }
      },
      () => {
        if (current) {
          setLoadFailed(true);
          setLoaded(true);
        }
      },
    );
    return () => {
      current = false;
    };
  }, [workspaceId, purpose]);

  const last = state.messages.at(-1);
  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [state.messages.length, last?.text, state.status]);

  // A question from the palette: sent once, as a new conversation, when the chat is ready for it. What's being written
  // in the open conversation finishes first; that conversation stays the person's, as New conversation leaves it.
  const taken = useRef<number | null>(null);
  useEffect(() => {
    if (!request || !loaded || state.pending || taken.current === request.id) {
      return;
    }
    taken.current = request.id;
    onRequestTaken?.(request.id);
    dispatch({ type: "reset" });
    void send(request.text, { fresh: true });
    // send is this render's; the request is what's waited on
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [request, loaded, state.pending]);

  async function send(text: string, { fresh = false }: { fresh?: boolean } = {}) {
    const message = text.trim();
    if (message === "" || (state.pending && !fresh)) {
      return;
    }
    setDraft("");
    dispatch({ type: "sent", text: message, at: new Date().toISOString() });
    let res: Response;
    try {
      res = await fetch(`/${encodeURIComponent(slug)}/assistant`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
        body: JSON.stringify({
          conversation_id: fresh ? null : state.conversationId,
          text: message,
          purpose,
          page: pageOf(pathname, slug),
        }),
      });
    } catch {
      dispatch({ type: "failed", message: "We couldn't reach Harbinger just now. Try again in a moment." });
      return;
    }
    if (!res.ok || !res.body) {
      let why = "Something went wrong on our side. Try again in a moment.";
      try {
        why = ((await res.json()) as { message?: string }).message ?? why;
      } catch {
        // not JSON: the general message
      }
      dispatch({ type: "failed", message: why });
      return;
    }
    const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = "";
    let finished = false;
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) {
          break;
        }
        const read = parseEvents(buffer + value);
        buffer = read.rest;
        for (const event of read.events) {
          finished ||= event.event === "done" || event.event === "error";
          dispatch({ type: "event", event });
        }
      }
    } catch {
      // the connection dropped: what came is kept, and the reply is stored for next time
    }
    if (!finished) {
      dispatch({ type: "failed", message: "The reply was cut off. Open Ask again to see the rest." });
    }
  }

  async function decide(proposal: Proposal, decision: "confirm" | "decline") {
    if (!state.conversationId) {
      return;
    }
    const res = await decideProposal(workspaceId, state.conversationId, proposal.id, decision);
    if (res.ok) {
      dispatch({ type: "decided", proposal: res.proposal });
    } else {
      dispatch({ type: "failed", message: res.message });
    }
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void send(draft);
    }
  }

  return (
    <div className={["flex min-h-0 flex-col gap-3", className].filter(Boolean).join(" ")}>
      <div
        role="log"
        aria-labelledby={label}
        aria-busy={state.pending}
        className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto"
      >
        <h2 id={label} className="sr-only">
          Conversation with Ask
        </h2>
        {!loaded && (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner aria-hidden="true" />
            Loading your conversation
          </p>
        )}
        {loadFailed && state.messages.length === 0 && (
          <p className="text-sm text-muted-foreground">
            Your earlier conversation couldn&apos;t be loaded just now. You can start a new one below.
          </p>
        )}
        {loaded && state.messages.length === 0 && (
          <div className="flex flex-col gap-3">
            <p className="text-muted-foreground">
              {purpose === "onboarding"
                ? "Tell Ask about your business, and it suggests what to start with. It's AI: it saves nothing " +
                  "until you confirm, and it can be wrong."
                : "Ask answers questions about your workspace, catches you up, and does things for you: it " +
                  "changes nothing until you confirm. It's AI, and it can be wrong."}
            </p>
            <ul className="flex flex-col items-start gap-2" aria-label="Suggestions">
              {suggestions(role, purpose).map((s) => (
                <li key={s}>
                  <Button
                    variant="outline"
                    size="sm"
                    className="h-auto text-left whitespace-normal"
                    onClick={() => send(s)}
                  >
                    {s}
                  </Button>
                </li>
              ))}
            </ul>
          </div>
        )}
        {state.messages.map((m) => (
          <ChatLine key={m.id} slug={slug} message={m} onDecide={decide} />
        ))}
        {state.status && (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner aria-hidden="true" />
            {state.status}
          </p>
        )}
        {state.pending && !state.status && last?.id !== PENDING_REPLY && (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <Spinner aria-hidden="true" />
            Thinking
          </p>
        )}
        {state.error && (
          <Alert variant="destructive">
            <AlertTitle>Ask couldn&apos;t finish that</AlertTitle>
            <AlertDescription>
              <p>{state.error}</p>
            </AlertDescription>
          </Alert>
        )}
        <div ref={end} />
      </div>
      <form
        className="flex flex-col gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          void send(draft);
        }}
      >
        <label htmlFor={`${label}-message`} className="sr-only">
          Message Ask
        </label>
        <Textarea
          id={`${label}-message`}
          ref={inputRef}
          value={draft}
          maxLength={MAX_MESSAGE}
          rows={2}
          placeholder={purpose === "onboarding" ? "Tell Ask about your business" : "Ask anything, or ask Ask to do it"}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={onKeyDown}
          className="max-h-40 resize-none"
        />
        <div className="flex items-center justify-between gap-2">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={state.pending || state.messages.length === 0}
            onClick={() => dispatch({ type: "reset" })}
          >
            <SquarePenIcon aria-hidden="true" />
            New conversation
          </Button>
          <Button type="submit" size="sm" disabled={state.pending || draft.trim() === ""}>
            <SendIcon aria-hidden="true" />
            Send
          </Button>
        </div>
      </form>
    </div>
  );
}

/** One message: the person's at the end, the assistant's at the start, with the pages it pointed to and the changes
 * it proposed. */
function ChatLine({
  slug,
  message,
  onDecide,
}: {
  slug: string;
  message: ChatMessage;
  onDecide: (p: Proposal, decision: "confirm" | "decline") => Promise<void>;
}) {
  const mine = message.role === "user";
  return (
    <Message align={mine ? "end" : "start"}>
      <MessageContent>
        <span className="sr-only">{mine ? "You said:" : "Ask said:"}</span>
        <Bubble variant={mine ? "default" : "muted"} align={mine ? "end" : "start"}>
          <BubbleContent className="whitespace-pre-wrap">{message.text}</BubbleContent>
        </Bubble>
        {message.links.length > 0 && (
          <ul className="flex flex-wrap gap-2">
            {message.links.map((l, i) => (
              <li key={`${l.path}-${i}`}>
                <Link href={linkHref(slug, l)} className={buttonVariants({ variant: "outline", size: "sm" })}>
                  {l.title}
                </Link>
              </li>
            ))}
          </ul>
        )}
        {message.proposals.map((p) => (
          <ProposalCard key={p.id} slug={slug} proposal={p} onDecide={onDecide} />
        ))}
      </MessageContent>
    </Message>
  );
}

/**
 * A change the assistant proposed, for the person to decide: what it does, then Confirm and Decline while it waits,
 * or what they decided. Nothing changes until they confirm.
 */
function ProposalCard({
  slug,
  proposal,
  onDecide,
}: {
  slug: string;
  proposal: Proposal;
  onDecide: (p: Proposal, decision: "confirm" | "decline") => Promise<void>;
}) {
  const [busy, setBusy] = useState(false);
  const heading = useId();
  async function decide(decision: "confirm" | "decline") {
    setBusy(true);
    try {
      await onDecide(proposal, decision);
    } finally {
      setBusy(false);
    }
  }
  if (proposal.action) {
    return (
      <ActionCard
        slug={slug}
        proposal={proposal}
        action={proposal.action}
        heading={heading}
        busy={busy}
        onDecide={decide}
      />
    );
  }
  if (!proposal.plan) {
    return null;
  }
  return (
    <section aria-labelledby={heading}>
      <Card size="sm">
        <CardHeader>
          <CardTitle>
            <h3 id={heading}>Save this setup plan?</h3>
          </CardTitle>
          <CardDescription>{proposal.summary}</CardDescription>
        </CardHeader>
        <CardContent>
          {proposal.plan.start === "core" ? (
            <p className="text-muted-foreground">
              The core alone: members, teams, domains, sign-in and apps. No app is added.
            </p>
          ) : (
            <PlanItems items={planItems(proposal.plan)} />
          )}
          <p className="text-muted-foreground">Confirming saves the plan; nothing is installed until you install it.</p>
        </CardContent>
        <CardFooter className="flex-wrap gap-2">
          {proposal.status === "pending" ? (
            <>
              <Button size="sm" disabled={busy} onClick={() => decide("confirm")}>
                {busy ? <Spinner aria-hidden="true" /> : <CheckIcon aria-hidden="true" />}
                Confirm
              </Button>
              <Button size="sm" variant="outline" disabled={busy} onClick={() => decide("decline")}>
                <XIcon aria-hidden="true" />
                Decline
              </Button>
            </>
          ) : (
            <p className="text-muted-foreground" role="status">
              {proposal.status === "confirmed" ? "Saved. It's on your overview." : "Declined. Nothing was saved."}
            </p>
          )}
        </CardFooter>
      </Card>
    </section>
  );
}

/**
 * A change through one of the API's operations, for the person to decide: what confirming does, what to know first
 * where it can't be taken back or reaches beyond the workspace, then Confirm and Decline; once decided, what it did,
 * with the page showing it.
 */
function ActionCard({
  slug,
  proposal,
  action,
  heading,
  busy,
  onDecide,
}: {
  slug: string;
  proposal: Proposal;
  action: ProposedAction;
  heading: string;
  busy: boolean;
  onDecide: (decision: "confirm" | "decline") => Promise<void>;
}) {
  const careful = action.caution !== "";
  return (
    <section aria-labelledby={heading}>
      <Card size="sm">
        <CardHeader>
          <CardTitle>
            <h3 id={heading}>{action.kind === "delete" ? "Delete this?" : "Make this change?"}</h3>
          </CardTitle>
          <CardDescription>{proposal.summary}</CardDescription>
        </CardHeader>
        <CardContent>
          <p className="text-muted-foreground">Through: {action.title}</p>
          {careful && proposal.status === "pending" && (
            <Alert variant="destructive">
              <TriangleAlertIcon aria-hidden="true" />
              <AlertDescription>{action.caution}</AlertDescription>
            </Alert>
          )}
        </CardContent>
        <CardFooter className="flex-wrap gap-2">
          {proposal.status === "pending" ? (
            <>
              <Button
                size="sm"
                variant={careful ? "destructive" : "default"}
                disabled={busy}
                onClick={() => onDecide("confirm")}
              >
                {busy ? <Spinner aria-hidden="true" /> : <CheckIcon aria-hidden="true" />}
                Confirm
              </Button>
              <Button size="sm" variant="outline" disabled={busy} onClick={() => onDecide("decline")}>
                <XIcon aria-hidden="true" />
                Decline
              </Button>
            </>
          ) : (
            <div className="flex flex-col items-start gap-2" role="status">
              <p className="text-muted-foreground">
                {proposal.status === "confirmed"
                  ? (proposal.outcome?.message ?? "Done.")
                  : "Declined. Nothing was changed."}
              </p>
              {proposal.outcome?.link && (
                <Link
                  href={linkHref(slug, proposal.outcome.link)}
                  className={buttonVariants({ variant: "outline", size: "sm" })}
                >
                  {proposal.outcome.link.title}
                </Link>
              )}
            </div>
          )}
        </CardFooter>
      </Card>
    </section>
  );
}
