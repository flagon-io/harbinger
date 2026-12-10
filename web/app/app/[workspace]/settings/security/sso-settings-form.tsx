"use client";

import { type FormEvent, useRef, useState } from "react";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { ClientAuthentication, SSOSettings } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";
import { type Protocol, protocolName } from "@/lib/sso";

import { saveConnection } from "./actions";

/** What an owner registers at their provider, the workspace's side: OpenID Connect's redirect URI, SAML's address. */
export type Registration = { redirectUri: string; spEntityId: string; acsUrl: string };

const protocols: readonly { value: Protocol; description: string }[] = [
  { value: "oidc", description: "Your provider's issuer URL, and a client it registers for Harbinger." },
  {
    value: "saml",
    description: "Your provider's entity ID, its single sign-on URL, and the certificate it signs with.",
  },
];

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

// The identity provider's settings, for an owner, by OpenID Connect or SAML 2.0. OpenID Connect: the redirect URI to
// register there first, then what the provider gives back, its issuer URL and the client ID it registered for
// Harbinger, and how Harbinger proves itself: by a client secret (the default, as every provider takes one) or by a
// key of its own (private_key_jwt: no secret is typed or kept; its public key's address is shown once saved, to
// register at the provider). The secret is write-only: never shown, never filled in; once one is saved, leaving it
// blank keeps it. SAML: the workspace's entity ID and ACS URL to register there first, then the provider's entity ID,
// single sign-on URL and signing certificates (public, so shown and filled in); no client, so no client
// authentication. Saving changes nothing about who may sign in: a test comes next. `current` is the connection's
// settings, to edit them (Cancel then goes back to them).
export function SSOSettingsForm({
  workspaceId,
  registration,
  current,
  onDone,
}: {
  workspaceId: string;
  registration: Registration;
  current?: SSOSettings;
  onDone?: () => void;
}) {
  const [protocol, setProtocol] = useState<Protocol>(current?.protocol ?? "oidc");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  // What's saved for the protocol chosen, to start from: nothing when switching to the other.
  const saved = current?.protocol === protocol ? current : undefined;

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
        message={
          failed &&
          formMessage(failed, [
            "protocol",
            "issuer",
            "client_id",
            "client_authentication",
            "client_secret",
            "sso_url",
            "certificates",
          ])
        }
        requestId={failed?.requestId}
      />
      <FieldGroup>
        <FieldSet>
          <FieldLegend variant="label">Protocol</FieldLegend>
          <input type="hidden" name="protocol" value={protocol} />
          <RadioGroup
            value={protocol}
            onValueChange={(v) => setProtocol(v as Protocol)}
            className="grid gap-3 sm:grid-cols-2"
          >
            {protocols.map((p) => {
              const id = `sso-protocol-${p.value}`;
              return (
                <FieldLabel
                  key={p.value}
                  htmlFor={id}
                  className="w-full cursor-pointer items-start gap-3 rounded-lg border p-4 font-normal has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-data-checked:border-brand has-data-checked:bg-transparent has-data-checked:ring-2 has-data-checked:ring-brand/30 dark:has-data-checked:bg-transparent"
                >
                  <RadioGroupItem id={id} value={p.value} className="mt-0.5" />
                  <span className="flex min-w-0 flex-col gap-1">
                    <span className="text-sm font-medium">{protocolName(p.value)}</span>
                    <span className="text-sm text-muted-foreground">{p.description}</span>
                  </span>
                </FieldLabel>
              );
            })}
          </RadioGroup>
          {current && current.protocol !== protocol && (
            <FieldDescription>
              Saving replaces your {protocolName(current.protocol)} settings with these.
            </FieldDescription>
          )}
        </FieldSet>
        {protocol === "oidc" ? (
          <OIDCFields
            key="oidc"
            redirectUri={registration.redirectUri}
            saved={saved}
            secretSaved={current?.protocol === "oidc" && current.client_authentication === "client_secret"}
            errors={failed?.errors}
          />
        ) : (
          <SAMLFields key="saml" registration={registration} saved={saved} errors={failed?.errors} />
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

type Errors = Record<string, string> | undefined;

/**
 * OpenID Connect's fields: the redirect URI to register, then the issuer URL, the client ID, how Harbinger proves
 * itself, and, for a client secret, the secret.
 */
function OIDCFields({
  redirectUri,
  saved,
  secretSaved,
  errors,
}: {
  redirectUri: string;
  saved?: SSOSettings;
  /** whether a secret is saved, for leaving it blank to keep it: switching to a secret from a key needs one typed */
  secretSaved: boolean;
  errors: Errors;
}) {
  const [method, setMethod] = useState<ClientAuthentication>(saved?.client_authentication ?? "client_secret");
  return (
    <>
      <RegisterValue
        label="Redirect URI"
        description="Register it at your identity provider, for the client below."
        value={redirectUri}
        copyLabel="Copy the redirect URI"
      />
      <FormField
        id="sso-issuer"
        label="Issuer URL"
        description="As your provider gives it, starting https://. Its discovery document says the rest."
        error={errorFor(errors, "issuer")}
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
            defaultValue={saved?.issuer}
            className="sm:max-w-xl"
          />
        )}
      </FormField>
      <FormField id="sso-client-id" label="Client ID" error={errorFor(errors, "client_id")}>
        {(control) => (
          <Input
            {...control}
            name="client_id"
            required
            maxLength={512}
            autoComplete="off"
            spellCheck={false}
            defaultValue={saved?.client_id ?? undefined}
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
        <FieldError>{errorFor(errors, "client_authentication")}</FieldError>
      </FieldSet>
      {method === "client_secret" && (
        <FormField
          id="sso-client-secret"
          label="Client secret"
          description={
            secretSaved
              ? "Saved, and never shown. Leave it blank to keep it, or enter a new one."
              : "Kept encrypted, and never shown again."
          }
          error={errorFor(errors, "client_secret")}
        >
          {(control) => (
            <Input
              {...control}
              type="password"
              name="client_secret"
              required={!secretSaved}
              maxLength={4096}
              autoComplete="new-password"
              placeholder={secretSaved ? "Saved; leave blank to keep it" : undefined}
              className="sm:max-w-md"
            />
          )}
        </FormField>
      )}
    </>
  );
}

/**
 * SAML's fields: the workspace's entity ID and ACS URL to register, then the provider's entity ID, its single sign-on
 * URL, and the certificates it signs with.
 */
function SAMLFields({
  registration,
  saved,
  errors,
}: {
  registration: Registration;
  saved?: SSOSettings;
  errors: Errors;
}) {
  return (
    <>
      <RegisterValue
        label="Entity ID"
        description="Harbinger's entity ID (the audience) for this workspace: register it at your identity provider."
        value={registration.spEntityId}
        copyLabel="Copy the entity ID"
      />
      <RegisterValue
        label="ACS URL"
        description="Where your provider posts its response: register it too, and have it sign its assertions."
        value={registration.acsUrl}
        copyLabel="Copy the ACS URL"
      />
      <FormField
        id="sso-saml-issuer"
        label="Identity provider's entity ID"
        description="As its metadata gives it: often a URL, though it needn't be one."
        error={errorFor(errors, "issuer")}
      >
        {(control) => (
          <Input
            {...control}
            name="issuer"
            required
            maxLength={2048}
            autoComplete="off"
            spellCheck={false}
            placeholder="https://idp.example.com/metadata"
            defaultValue={saved?.issuer}
            className="sm:max-w-xl"
          />
        )}
      </FormField>
      <FormField
        id="sso-saml-sso-url"
        label="Single sign-on URL"
        description="Where your provider signs people in, starting https://: its HTTP-Redirect binding's address."
        error={errorFor(errors, "sso_url")}
      >
        {(control) => (
          <Input
            {...control}
            type="url"
            name="sso_url"
            required
            maxLength={2048}
            autoComplete="off"
            spellCheck={false}
            placeholder="https://idp.example.com/sso/saml"
            defaultValue={saved?.saml?.sso_url}
            className="sm:max-w-xl"
          />
        )}
      </FormField>
      <FormField
        id="sso-saml-certificates"
        label="Signing certificate"
        description="The certificate your provider signs with, PEM, as its metadata gives it. While it rolls over, paste the next one after it: three at most."
        error={errorFor(errors, "certificates")}
      >
        {(control) => (
          <Textarea
            {...control}
            name="certificates"
            required
            maxLength={32768}
            rows={6}
            autoComplete="off"
            spellCheck={false}
            placeholder={"-----BEGIN CERTIFICATE-----\n…\n-----END CERTIFICATE-----"}
            defaultValue={saved?.saml?.certificates}
            className="font-mono text-xs sm:max-w-xl"
          />
        )}
      </FormField>
    </>
  );
}

/** Something to register at the provider, with its copy button: the workspace's side of the connection. */
function RegisterValue({
  label,
  description,
  value,
  copyLabel,
}: {
  label: string;
  description: string;
  value: string;
  copyLabel: string;
}) {
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm font-medium">{label}</p>
      <p className="text-sm text-muted-foreground">{description}</p>
      <div className="flex items-center gap-2 sm:max-w-xl">
        <code className="min-w-0 flex-1 rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">{value}</code>
        <CopyButton value={value} label={copyLabel} />
      </div>
    </div>
  );
}
