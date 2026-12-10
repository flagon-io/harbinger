"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { NewSecret } from "@harbinger/ui/components/new-secret";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import type { EventType, NewWebhook } from "@/lib/webhooks";

import { type CreateWebhookResult, createWebhook } from "../actions";

// A new webhook: its payload URL, what it's for, what it's sent (the ping alone, or events chosen one by one, once
// there are any to choose), and whether it's on. Added with an Idempotency-Key; its secret is then shown here, once, in
// place of the form, and once it's stored, it's on to the webhook's page.
export function NewWebhookForm({
  workspaceId,
  slug,
  eventTypes,
}: {
  workspaceId: string;
  slug: string;
  /** the types a webhook may choose: never the ping, which every one gets */
  eventTypes: readonly EventType[];
}) {
  const router = useRouter();
  const [stamp] = useIdempotencyKey();
  const [which, setWhich] = useState("ping");
  const [chosen, setChosen] = useState<string[]>([]);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<CreateWebhookResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    data.delete("event_types");
    if (which === "chosen") {
      for (const name of chosen) {
        data.append("event_types", name);
      }
    }
    stamp(data);
    setPending(true);
    const res = await createWebhook(workspaceId, data);
    setPending(false);
    setResult(res);
  }

  if (result?.ok) {
    return (
      <Added webhook={result.webhook} onDone={() => router.push(`/${slug}/settings/webhooks/${result.webhook.id}`)} />
    );
  }

  const errors = failed?.errors;
  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title="The webhook wasn't added"
        message={failed && formMessage(failed, ["url", "description", "event_types", "active"])}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        <FormField
          id="webhook-url"
          label="Payload URL"
          description="Where we send each delivery: an https URL on port 443, reachable from the internet."
          error={errorFor(errors, "url")}
        >
          {(control) => (
            <Input
              {...control}
              type="url"
              name="url"
              required
              maxLength={2048}
              autoComplete="off"
              placeholder="https://example.com/harbinger/webhooks"
              className="sm:max-w-xl"
            />
          )}
        </FormField>
        <FormField
          id="webhook-description"
          label="Description"
          description="Optional: what it's for, to tell it apart."
          error={errorFor(errors, "description")}
        >
          {(control) => (
            <Input {...control} name="description" maxLength={200} autoComplete="off" className="sm:max-w-md" />
          )}
        </FormField>
        <FieldSet>
          <FieldLegend variant="label">Which events should trigger this webhook?</FieldLegend>
          <RadioGroup value={which} onValueChange={(value) => setWhich(String(value))}>
            <Field orientation="horizontal">
              <RadioGroupItem id="events-ping" value="ping" />
              <FieldContent>
                <FieldLabel htmlFor="events-ping">Just the ping</FieldLabel>
                <FieldDescription>Sent when it&apos;s added, and whenever you ask, to check it.</FieldDescription>
              </FieldContent>
            </Field>
            <Field orientation="horizontal" data-disabled={eventTypes.length === 0 || undefined}>
              <RadioGroupItem id="events-chosen" value="chosen" disabled={eventTypes.length === 0} />
              <FieldContent>
                <FieldLabel htmlFor="events-chosen">Let me select individual events</FieldLabel>
                <FieldDescription>
                  {eventTypes.length === 0
                    ? "There are none to choose yet: the workspace's own events come later, and will be listed here."
                    : "Only the events you choose, beside the ping."}
                </FieldDescription>
              </FieldContent>
            </Field>
          </RadioGroup>
          {which === "chosen" && eventTypes.length > 0 && (
            <div role="group" aria-label="Events" className="flex flex-col gap-3 ps-7">
              {eventTypes.map((t) => (
                <Field key={t.name} orientation="horizontal">
                  <Checkbox
                    id={`event-${t.name}`}
                    checked={chosen.includes(t.name)}
                    onCheckedChange={(on) =>
                      setChosen(on ? [...chosen, t.name] : chosen.filter((name) => name !== t.name))
                    }
                  />
                  <FieldContent>
                    <FieldLabel htmlFor={`event-${t.name}`} className="font-mono">
                      {t.name}
                    </FieldLabel>
                    <FieldDescription>{t.description}</FieldDescription>
                  </FieldContent>
                </Field>
              ))}
            </div>
          )}
        </FieldSet>
        <Field orientation="horizontal">
          <Checkbox id="webhook-active" name="active" defaultChecked />
          <FieldContent>
            <FieldLabel htmlFor="webhook-active">Active</FieldLabel>
            <FieldDescription>We&apos;ll send it deliveries. An inactive webhook is sent nothing.</FieldDescription>
          </FieldContent>
        </Field>
      </FieldGroup>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Link href={`/${slug}/settings/webhooks`} className={buttonVariants({ variant: "outline" })}>
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Add webhook
        </Button>
      </div>
    </form>
  );
}

// The webhook, added: its secret shown once. A replay of a lost answer (the same Idempotency-Key) can't show it
// again, so then it says where the webhook is, to rotate its secret if it was never copied.
function Added({ webhook, onDone }: { webhook: NewWebhook; onDone: () => void }) {
  if (webhook.secret) {
    return (
      <NewSecret
        kind="signing secret"
        name={`the signing secret for ${webhook.url}`}
        secret={webhook.secret}
        storeIn="your service's secrets, where it checks each delivery's signature"
        onDone={onDone}
      >
        <p>
          We&apos;ve sent it a ping. Each delivery&apos;s <code className="font-mono">webhook-signature</code> header is
          signed with this secret: check it before trusting what&apos;s sent.
        </p>
      </NewSecret>
    );
  }
  return (
    <Alert>
      <AlertTitle>The webhook was added already</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3">
        <p>
          A secret is shown only once, and this one was shown to an earlier try. If you didn&apos;t copy it, rotate it
          on the webhook&apos;s page.
        </p>
        <Button variant="outline" size="sm" onClick={onDone}>
          Go to the webhook
        </Button>
      </AlertDescription>
    </Alert>
  );
}
