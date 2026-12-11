"use client";

import { RotateCcwIcon, SendIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { createContext, type ReactNode, use, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { NewSecret } from "@harbinger/ui/components/new-secret";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { type PingResult as Ping, pingResult, pingSentence } from "@/lib/connection-checks";
import type { RotatedSecret } from "@/lib/webhooks";

import { Announce } from "../../_settings/connection-steps";
import { pingDelivery, pingWebhook, redeliver, removeWebhook, rotateSecret } from "../actions";

// What a webhook's page does beyond its settings: rotating its secret (the new one shown here, once), pinging it,
// redelivering an event, and removing it. Each POST carries a fresh Idempotency-Key, so a double click is one.

/** Rotating the secret, asked first; the new secret then stands in its place until it's stored. */
export function RotateSecret({ workspaceId, webhookId }: { workspaceId: string; webhookId: string }) {
  const router = useRouter();
  const [rotated, setRotated] = useState<RotatedSecret>();
  if (rotated?.secret) {
    return (
      <NewSecret
        kind="signing secret"
        name="the new signing secret"
        secret={rotated.secret}
        storeIn="your service's secrets, beside the old one until it's moved over"
        onDone={() => {
          setRotated(undefined);
          router.refresh();
        }}
      >
        <p>The old secret keeps signing deliveries beside this one for 24 hours, so nothing is missed meanwhile.</p>
      </NewSecret>
    );
  }
  return (
    <ConfirmButton
      label="Rotate secret"
      title="Rotate the signing secret?"
      description="A new secret is made and shown once. The current one keeps signing beside it for 24 hours, then stops: move your service to the new one before then."
      confirm="Rotate secret"
      destructive={false}
      action={async () => {
        const res = await rotateSecret(workspaceId, webhookId, crypto.randomUUID());
        if (!res.ok) {
          return res;
        }
        setRotated(res.rotated);
        return undefined;
      }}
    />
  );
}

// A ping's result, shared by the button that sends it (in the deliveries' header) and the panel that shows it (in
// their body): PingArea holds it for both.
type PingState =
  | { state: "idle" }
  | { state: "sending" }
  | { state: "done"; at: string; result: Ping }
  | { state: "waiting"; at: string };

const PingContext = createContext<{ ping: PingState; setPing: (p: PingState) => void }>({
  ping: { state: "idle" },
  setPing: () => {},
});

/** Holds a ping's result for SendPing and PingOutcome, inside it. */
export function PingArea({ children }: { children: ReactNode }) {
  const [ping, setPing] = useState<PingState>({ state: "idle" });
  return <PingContext value={{ ping, setPing }}>{children}</PingContext>;
}

/** How often, and how many times, a ping's delivery is asked for until its first try is in. */
const POLL_EVERY_MS = 1000;
const POLLS = 20;

/** Sends a ping now, for a webhook that's on, then waits for its first try: its result is PingOutcome's to show. */
export function SendPing({ workspaceId, webhookId }: { workspaceId: string; webhookId: string }) {
  const { ping, setPing } = use(PingContext);
  const pending = ping.state === "sending";
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={pending}
      onClick={async () => {
        setPing({ state: "sending" });
        let res = await pingWebhook(workspaceId, webhookId, crypto.randomUUID());
        for (let i = 0; res.ok && !res.delivery.last_attempt && i < POLLS; i++) {
          await new Promise((resolve) => setTimeout(resolve, POLL_EVERY_MS));
          res = await pingDelivery(workspaceId, webhookId, res.delivery.id);
        }
        if (!res.ok) {
          setPing({ state: "idle" });
          toast.add({ title: "The ping wasn't sent", description: res.message, type: "error" });
          return;
        }
        const result = pingResult(res.delivery);
        setPing(
          result
            ? { state: "done", at: res.delivery.last_attempt?.attempted_at ?? res.delivery.created_at, result }
            : { state: "waiting", at: res.delivery.created_at },
        );
      }}
    >
      {pending ? <Spinner aria-hidden /> : <SendIcon aria-hidden data-icon="inline-start" />}
      Send ping
    </Button>
  );
}

/** The last ping's result: delivered or failed, the status and time it answered in, and a short excerpt of its answer. */
export function PingOutcome() {
  const { ping } = use(PingContext);
  if (ping.state === "idle") {
    return null;
  }
  if (ping.state === "sending") {
    return (
      <p className="flex items-center gap-2 text-sm text-muted-foreground">
        <Spinner aria-hidden /> Sending a ping…
      </p>
    );
  }
  if (ping.state === "waiting") {
    const text = "The ping is queued: it's listed below once it's tried.";
    return (
      <div className="text-sm text-muted-foreground">
        <p>{text}</p>
        <Announce text={text} />
      </div>
    );
  }
  const r = ping.result;
  return (
    <section aria-labelledby="ping-result">
      <Card size="sm">
        <CardHeader>
          <CardTitle>
            <h3 id="ping-result">Ping</h3>
          </CardTitle>
          <CardDescription className="tabular-nums">
            {r.status ? `${r.status} · ` : ""}
            {r.ms} ms · <LocalTime value={ping.at} withTime />
          </CardDescription>
          <CardAction>
            <StatusBadge tone={r.passed ? "live" : "failed"}>{r.passed ? "Delivered" : "Failed"}</StatusBadge>
          </CardAction>
        </CardHeader>
        <CardContent>
          {r.status ? (
            r.excerpt ? (
              <p className="flex flex-col gap-1">
                <span className="text-muted-foreground">It answered:</span>
                <code className="rounded-md bg-muted px-2 py-1 font-mono text-xs break-all">{r.excerpt}</code>
              </p>
            ) : (
              <p className="text-muted-foreground">It answered with an empty body.</p>
            )
          ) : (
            <p className="text-destructive">It didn&apos;t answer: {r.error ?? "no response"}.</p>
          )}
          {!r.passed && (
            <p>
              <span className="font-medium">To fix:</span> answer a delivery with a 2xx status within ten seconds:
              anything else is retried.
            </p>
          )}
          <Announce text={pingSentence(r)} />
        </CardContent>
      </Card>
    </section>
  );
}

/** Sends one delivery's event again, as a new delivery. */
export function Redeliver({
  workspaceId,
  webhookId,
  deliveryId,
}: {
  workspaceId: string;
  webhookId: string;
  deliveryId: string;
}) {
  const [pending, setPending] = useState(false);
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={pending}
      onClick={async () => {
        setPending(true);
        const res = await redeliver(workspaceId, webhookId, deliveryId, crypto.randomUUID());
        setPending(false);
        toast.add(
          res.ok
            ? { title: "Sent again", type: "success" }
            : { title: "It wasn't sent again", description: res.message, type: "error" },
        );
      }}
    >
      {pending ? <Spinner aria-hidden /> : <RotateCcwIcon aria-hidden data-icon="inline-start" />}
      Redeliver
    </Button>
  );
}

/** Removing the webhook, asked first; then back to the list. */
export function RemoveWebhook({
  workspaceId,
  webhookId,
  slug,
}: {
  workspaceId: string;
  webhookId: string;
  slug: string;
}) {
  const router = useRouter();
  return (
    <ConfirmButton
      label="Remove webhook"
      title="Remove this webhook?"
      description="Nothing more is sent to it, and its deliveries are deleted. This can't be undone."
      confirm="Remove webhook"
      action={async () => {
        const res = await removeWebhook(workspaceId, webhookId);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: "Webhook removed", type: "success" });
        router.push(`/${slug}/settings/webhooks`);
      }}
    />
  );
}
