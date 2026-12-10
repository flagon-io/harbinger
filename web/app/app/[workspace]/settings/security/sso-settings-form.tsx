"use client";

import { type FormEvent, useRef, useState } from "react";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { ClientAuthentication, SSOSettings } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";

import { saveConnection } from "./actions";

// The identity provider's settings, for an owner: the redirect URI to register there first, then what the provider
// gives back, its issuer URL and the client ID it registered for Harbinger, and how Harbinger proves itself: by a
// client secret (the default, as every provider takes one) or by a key of its own (private_key_jwt: no secret is
// typed or kept; its public key's address is shown once saved, to register at the provider). The secret is
// write-only: never shown, never filled in; once one is saved, leaving it blank keeps it. Saving changes nothing about
// who may sign in: a test comes next. `current` is the connection's settings, to edit them (Cancel goes back to them).

const METHODS: { value: ClientAuthentication; label: string; description: string }[] = [
  {
    value: "client_secret",
    label: "A client secret",
    description: "The secret your provider gives you, kept encrypted.",
  },
  {
    value: "private_key_jwt",
    label: "A key of Harbinger's (private_key_jwt)",
    description: "No secret kept: once saved, register the public key's address at your provider.",
  },
];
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
  const [method, setMethod] = useState<ClientAuthentication>(current?.client_authentication ?? "client_secret");
  // A secret is kept only by settings that use one: switching to a secret from a key needs one typed.
  const hasSecret = current?.client_authentication === "client_secret";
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
        message={failed && formMessage(failed, ["issuer", "client_id", "client_authentication", "client_secret"])}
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
        <FieldSet>
          <FieldLegend variant="label">How Harbinger proves itself to your provider</FieldLegend>
          <RadioGroup
            aria-label="Client authentication"
            name="client_authentication"
            value={method}
            onValueChange={(value) => setMethod(value as ClientAuthentication)}
            className="flex flex-col gap-2 sm:max-w-xl"
          >
            {METHODS.map((m) => (
              <FieldLabel
                key={m.value}
                htmlFor={`sso-auth-${m.value}`}
                className="flex cursor-pointer items-start gap-3 rounded-lg border p-3 font-normal has-data-checked:border-primary"
              >
                <RadioGroupItem id={`sso-auth-${m.value}`} value={m.value} className="mt-0.5" />
                <span className="flex min-w-0 flex-col gap-1">
                  <span className="text-sm font-medium">{m.label}</span>
                  <span className="text-xs text-muted-foreground">{m.description}</span>
                </span>
              </FieldLabel>
            ))}
          </RadioGroup>
          <FieldError>{errorFor(failed?.errors, "client_authentication")}</FieldError>
        </FieldSet>
        {method === "client_secret" && (
          <FormField
            id="sso-client-secret"
            label="Client secret"
            description={
              hasSecret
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
                required={!hasSecret}
                maxLength={4096}
                autoComplete="new-password"
                placeholder={hasSecret ? "Saved; leave blank to keep it" : undefined}
                className="sm:max-w-md"
              />
            )}
          </FormField>
        )}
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
