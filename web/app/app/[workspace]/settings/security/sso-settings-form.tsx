"use client";

import { type FormEvent, useRef, useState } from "react";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { SSOSettings } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";

import { saveConnection } from "./actions";

// The identity provider's settings, for an owner: the redirect URI to register there first, then what the provider
// gives back, its issuer URL and the client ID and secret it registered for Harbinger. The secret is write-only: never
// shown, never filled in; once one is saved, leaving it blank keeps it. Saving changes nothing about who may sign in:
// a test comes next. `current` is the connection's settings, to edit them (Cancel then goes back to them).
export function SSOSettingsForm({
  workspaceId,
  redirectUri,
  current,
  onDone,
}: {
  workspaceId: string;
  redirectUri: string;
  current?: SSOSettings;
  onDone?: () => void;
}) {
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await saveConnection(workspaceId, new FormData(event.currentTarget));
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "Single sign-on's settings saved", description: "Test them next.", type: "success" });
      onDone?.();
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title="The settings weren't saved"
        message={failed && formMessage(failed, ["issuer", "client_id", "client_secret"])}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        <RedirectUri value={redirectUri} />
        <FormField
          id="sso-issuer"
          label="Issuer URL"
          description="As your provider gives it, starting https://. Its discovery document says the rest."
          error={errorFor(failed?.errors, "issuer")}
        >
          {(control) => (
            <Input
              {...control}
              type="url"
              name="issuer"
              required
              maxLength={2048}
              autoComplete="off"
              spellCheck={false}
              placeholder="https://login.example.com"
              defaultValue={current?.issuer}
              className="sm:max-w-xl"
            />
          )}
        </FormField>
        <FormField id="sso-client-id" label="Client ID" error={errorFor(failed?.errors, "client_id")}>
          {(control) => (
            <Input
              {...control}
              name="client_id"
              required
              maxLength={512}
              autoComplete="off"
              spellCheck={false}
              defaultValue={current?.client_id}
              className="sm:max-w-md"
            />
          )}
        </FormField>
        <FormField
          id="sso-client-secret"
          label="Client secret"
          description={
            current
              ? "Saved, and never shown. Leave it blank to keep it, or enter a new one."
              : "Kept encrypted, and never shown again."
          }
          error={errorFor(failed?.errors, "client_secret")}
        >
          {(control) => (
            <Input
              {...control}
              type="password"
              name="client_secret"
              required={!current}
              maxLength={4096}
              autoComplete="new-password"
              placeholder={current ? "Saved; leave blank to keep it" : undefined}
              className="sm:max-w-md"
            />
          )}
        </FormField>
      </FieldGroup>
      <div className="flex justify-end gap-2">
        {onDone && current && (
          <Button type="button" variant="outline" disabled={pending} onClick={onDone}>
            Cancel
          </Button>
        )}
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Save
        </Button>
      </div>
    </form>
  );
}

/** The redirect URI to register at the provider, with its copy button: the same for every workspace. */
export function RedirectUri({ value }: { value: string }) {
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm font-medium">Redirect URI</p>
      <p className="text-sm text-muted-foreground">Register it at your identity provider, for the client below.</p>
      <div className="flex items-center gap-2 sm:max-w-xl">
        <code className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">{value}</code>
        <CopyButton value={value} label="Copy the redirect URI" />
      </div>
    </div>
  );
}
