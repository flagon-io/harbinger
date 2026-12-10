"use client";

import { RotateCcwIcon, SendIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { NewSecret } from "@harbinger/ui/components/new-secret";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { RotatedSecret } from "@/lib/webhooks";

import { pingWebhook, redeliver, removeWebhook, rotateSecret } from "../actions";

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

/** Sends a ping now, for a webhook that's on. */
export function SendPing({ workspaceId, webhookId }: { workspaceId: string; webhookId: string }) {
  const [pending, setPending] = useState(false);
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={pending}
      onClick={async () => {
        setPending(true);
        const res = await pingWebhook(workspaceId, webhookId, crypto.randomUUID());
        setPending(false);
        toast.add(
          res.ok
            ? { title: "Ping sent", description: "It's listed below once it's delivered.", type: "success" }
            : { title: "The ping wasn't sent", description: res.message, type: "error" },
        );
      }}
    >
      {pending ? <Spinner aria-hidden /> : <SendIcon aria-hidden data-icon="inline-start" />}
      Send ping
    </Button>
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
