"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import type { Webhook } from "@/lib/webhooks";

import { updateWebhook } from "../actions";

// A webhook's settings: its URL, what it's for, and whether it's on. Switching it off ends its pending deliveries.
export function WebhookSettings({ workspaceId, webhook }: { workspaceId: string; webhook: Webhook }) {
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await updateWebhook(workspaceId, webhook.id, new FormData(event.currentTarget));
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "Webhook saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title="The webhook wasn't saved"
        message={failed && formMessage(failed, ["url", "description", "active"])}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        <FormField id="webhook-url" label="Payload URL" error={errorFor(failed?.errors, "url")}>
          {(control) => (
            <Input
              {...control}
              type="url"
              name="url"
              required
              maxLength={2048}
              autoComplete="off"
              defaultValue={webhook.url}
              className="sm:max-w-xl"
            />
          )}
        </FormField>
        <FormField id="webhook-description" label="Description" error={errorFor(failed?.errors, "description")}>
          {(control) => (
            <Input
              {...control}
              name="description"
              maxLength={200}
              autoComplete="off"
              defaultValue={webhook.description}
              className="sm:max-w-md"
            />
          )}
        </FormField>
        <Field orientation="horizontal">
          <Checkbox id="webhook-active" name="active" defaultChecked={webhook.active} />
          <FieldContent>
            <FieldLabel htmlFor="webhook-active">Active</FieldLabel>
            <FieldDescription>
              We&apos;ll send it deliveries. Switched off, it&apos;s sent nothing, and its pending deliveries end.
            </FieldDescription>
          </FieldContent>
        </Field>
      </FieldGroup>
      <div className="flex justify-end">
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Save
        </Button>
      </div>
    </form>
  );
}
