"use client";

import { PlusIcon, XIcon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import {
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import {
  type App,
  MAX_REDIRECT_URIS,
  reasonField,
  type ScopeKind,
  type ScopeReason,
  scopeField,
  type Visibility,
  visibilityLabel,
} from "@/lib/apps";
import { errorFor, formMessage } from "@/lib/forms";
import { slugFrom } from "@/lib/session";
import type { Scope } from "@/lib/tokens";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createApp, updateApp } from "./actions";
import { appSections } from "./app-sections";

const FIELDS = [
  "name",
  "slug",
  "description",
  "homepage_url",
  "redirect_uris",
  "oauth_scopes",
  "installation_scopes",
  "webhook_url",
  "visibility",
];

/**
 * An app's form: registering one (no `app`), or changing what it asks for (its draft). Its name and words, where it
 * sends people back to, what it may ask a person for and what it asks of a workspace, each with why, and where it may
 * be installed. Saved, a new app goes to its own page; a change stays here, drawn again from the API.
 */
export function AppForm({
  app,
  workspaceId,
  base,
  oauth,
  installation,
}: {
  app?: App;
  /** the workspace that owns it, or will */
  workspaceId: string;
  base: string;
  oauth: readonly Scope[];
  installation: readonly Scope[];
}) {
  const router = useRouter();
  const [stamp] = useIdempotencyKey();
  const [name, setName] = useState(app?.name ?? "");
  const [slug, setSlug] = useState("");
  const [slugTouched, setSlugTouched] = useState(false);
  const [uris, setUris] = useState<string[]>(app && app.redirect_uris.length > 0 ? app.redirect_uris : [""]);
  const [visibility, setVisibility] = useState<Visibility>(app?.visibility ?? "private");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const shownSlug = slugTouched ? slug : slugFrom(name);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    data.set("visibility", visibility);
    setPending(true);
    if (app) {
      const res = await updateApp(app.id, data);
      setPending(false);
      setResult(res);
      if (res.ok) {
        toast.add({ title: "Changes saved", type: "success" });
      }
      return;
    }
    data.set("slug", shownSlug);
    stamp(data);
    const res = await createApp(workspaceId, data);
    if (res.ok) {
      router.push(`${base}/${res.app.id}`);
      return;
    }
    setPending(false);
    setResult(res);
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-10">
      <FailedAlert
        title={app ? "The changes weren't saved" : "The app wasn't registered"}
        message={
          failed &&
          formMessage(failed, [...FIELDS, ...Object.keys(errors ?? {}).filter((field) => field.includes("_reason:"))])
        }
        requestId={failed?.requestId}
      />
      <SettingsSection {...appSections.general}>
        <FieldGroup>
          <FormField
            id="app-name"
            label="Name"
            description="Something people will recognize and trust: it's shown wherever they're asked to let it in."
            error={errorFor(errors, "name")}
          >
            {(control) => (
              <Input
                {...control}
                name="name"
                required
                maxLength={100}
                autoComplete="off"
                data-1p-ignore
                data-lpignore="true"
                className="sm:max-w-md"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            )}
          </FormField>
          {app ? null : (
            <FormField
              id="app-slug"
              label="Slug"
              description="Its handle, in its install link: 3 to 40 lowercase letters, digits and hyphens. It never changes."
              error={errorFor(errors, "slug")}
            >
              {(control) => (
                <Input
                  {...control}
                  required
                  minLength={3}
                  maxLength={40}
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                  className="font-mono sm:max-w-md"
                  value={shownSlug}
                  onChange={(e) => {
                    setSlugTouched(true);
                    setSlug(e.target.value);
                  }}
                />
              )}
            </FormField>
          )}
          <FormField
            id="app-description"
            label="Description"
            description="What it does, in up to 500 characters: shown to everyone who uses it."
            error={errorFor(errors, "description")}
          >
            {(control) => (
              <Textarea {...control} name="description" maxLength={500} defaultValue={app?.description ?? ""} />
            )}
          </FormField>
          <FormField
            id="app-homepage"
            label="Homepage URL"
            description="Where people learn more about it: an https address. Optional."
            error={errorFor(errors, "homepage_url")}
          >
            {(control) => (
              <Input
                {...control}
                name="homepage_url"
                type="url"
                inputMode="url"
                maxLength={2048}
                placeholder="https://example.com"
                className="sm:max-w-md"
                defaultValue={app?.homepage_url ?? ""}
              />
            )}
          </FormField>
          <RedirectURIs uris={uris} onChange={setUris} error={errorFor(errors, "redirect_uris")} />
        </FieldGroup>
      </SettingsSection>
      <SettingsSection {...appSections.permissions}>
        <FieldGroup>
          <ScopeReasons
            kind="installation"
            legend="Installation scopes"
            description="What it asks of a workspace that installs it, acting as itself. Workspace scopes only. Say why it needs each: the workspace's owners and admins read it before they install it."
            scopes={installation}
            chosen={app?.installation_scopes ?? []}
            errors={errors}
          />
          <ScopeReasons
            kind="oauth"
            legend="OAuth scopes"
            description="What it may ask a person for, acting as them once they agree. It needs a redirect URI too. Say why it needs each: they read it before they agree."
            scopes={oauth}
            chosen={app?.oauth_scopes ?? []}
            errors={errors}
          />
          <FormField
            id="app-webhook"
            label="Webhook URL"
            description="Where its installations' events go: an https address on a public host. It needs installation scopes. Optional."
            error={errorFor(errors, "webhook_url")}
          >
            {(control) => (
              <Input
                {...control}
                name="webhook_url"
                type="url"
                inputMode="url"
                maxLength={2048}
                placeholder="https://example.com/webhooks"
                className="sm:max-w-md"
                defaultValue={app?.webhook_url ?? ""}
              />
            )}
          </FormField>
        </FieldGroup>
      </SettingsSection>
      <SettingsSection {...appSections.visibility}>
        <RadioGroup
          aria-labelledby={appSections.visibility.id}
          value={visibility}
          onValueChange={(value) => setVisibility(value === "public" ? "public" : "private")}
          className="flex flex-col gap-3"
        >
          {(["private", "public"] as const).map((v) => (
            <FieldLabel
              key={v}
              htmlFor={`visibility-${v}`}
              className="flex cursor-pointer items-start gap-3 rounded-lg border p-3 font-normal has-data-checked:border-primary"
            >
              <RadioGroupItem id={`visibility-${v}`} value={v} className="mt-0.5" />
              <span className="flex flex-col gap-0.5">
                <span className="text-sm font-medium">{visibilityLabel(v)}</span>
                <span className="text-sm text-muted-foreground">{visibilityHint[v]}</span>
              </span>
            </FieldLabel>
          ))}
        </RadioGroup>
        {errorFor(errors, "visibility") && <FieldError>{errorFor(errors, "visibility")}</FieldError>}
      </SettingsSection>
      <div className="flex justify-end gap-2 border-t pt-6">
        {!app && (
          <Link href={base} className={buttonVariants({ variant: "outline" })}>
            Cancel
          </Link>
        )}
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {app ? "Save changes" : "Register app"}
        </Button>
      </div>
    </form>
  );
}

const visibilityHint: Record<Visibility, string> = {
  private: "Only this workspace's owners and admins can install it, here.",
  public: "Any workspace's owners and admins can install it from its install link.",
};

// Where its OAuth client may send people back to: a row each, up to ten, matched exactly.
function RedirectURIs({
  uris,
  onChange,
  error,
}: {
  uris: string[];
  onChange: (uris: string[]) => void;
  error?: string;
}) {
  return (
    <FieldSet data-invalid={error ? true : undefined}>
      <FieldLegend variant="label">Redirect URIs</FieldLegend>
      <FieldDescription>
        Where people are sent back to once they agree, matched exactly: https, or http on 127.0.0.1, [::1] or localhost
        for development. No wildcards. Up to {MAX_REDIRECT_URIS}.
      </FieldDescription>
      <ul className="flex flex-col gap-2">
        {uris.map((uri, i) => (
          <li key={i} className="flex items-center gap-2">
            <Input
              name="redirect_uris"
              type="url"
              inputMode="url"
              aria-label={`Redirect URI ${i + 1}`}
              aria-invalid={error ? true : undefined}
              maxLength={2048}
              placeholder="https://example.com/oauth/callback"
              className="sm:max-w-md"
              value={uri}
              onChange={(e) => onChange(uris.map((u, j) => (j === i ? e.target.value : u)))}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={`Remove redirect URI ${i + 1}`}
              onClick={() => onChange(uris.length > 1 ? uris.filter((_, j) => j !== i) : [""])}
            >
              <XIcon aria-hidden />
            </Button>
          </li>
        ))}
      </ul>
      <div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={uris.length >= MAX_REDIRECT_URIS}
          onClick={() => onChange([...uris, ""])}
        >
          <PlusIcon aria-hidden data-icon="inline-start" />
          Add a redirect URI
        </Button>
      </div>
      <FieldError>{error}</FieldError>
    </FieldSet>
  );
}

// The scopes of a kind an app may ask for, each a checkbox with what it allows, and, once ticked, why the app needs it.
// A scope it asks for that the catalog no longer offers is kept, to untick.
function ScopeReasons({
  kind,
  legend,
  description,
  scopes,
  chosen,
  errors,
}: {
  kind: ScopeKind;
  legend: string;
  description: string;
  scopes: readonly Scope[];
  chosen: readonly ScopeReason[];
  errors?: Record<string, string>;
}) {
  const [picked, setPicked] = useState<Record<string, string>>(() =>
    Object.fromEntries(chosen.map((s) => [s.name, s.reason])),
  );
  const listed = [
    ...scopes.map((s) => ({ name: s.name, description: s.description })),
    ...chosen
      .filter((c) => !scopes.some((s) => s.name === c.name))
      .map((c) => ({ name: c.name, description: "No longer offered: untick it." })),
  ];
  const error = errorFor(errors, scopeField(kind));
  return (
    <FieldSet data-invalid={error ? true : undefined}>
      <FieldLegend variant="label">{legend}</FieldLegend>
      <FieldDescription>{description}</FieldDescription>
      <div className="flex flex-col divide-y rounded-lg border">
        {listed.map((scope) => {
          const id = `${kind}-${scope.name.replaceAll(":", "-")}`;
          const on = Object.hasOwn(picked, scope.name);
          const reasonError = errors?.[reasonField(kind, scope.name)];
          return (
            <div key={scope.name} className="flex flex-col gap-2 px-4 py-3">
              <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-4">
                <div className="flex min-w-0 items-center gap-3 sm:w-56 sm:shrink-0">
                  <Checkbox
                    id={id}
                    checked={on}
                    aria-invalid={error ? true : undefined}
                    aria-describedby={`${id}-description`}
                    onCheckedChange={(checked) =>
                      setPicked((p) => {
                        const next = { ...p };
                        if (checked) {
                          next[scope.name] = p[scope.name] ?? "";
                        } else {
                          delete next[scope.name];
                        }
                        return next;
                      })
                    }
                  />
                  <Label htmlFor={id} className="font-mono text-sm font-normal">
                    {scope.name}
                  </Label>
                </div>
                <p id={`${id}-description`} className="ps-7 text-sm text-muted-foreground sm:ps-0">
                  {scope.description}
                </p>
              </div>
              {on && (
                <div className="ps-7">
                  <input type="hidden" name={scopeField(kind)} value={scope.name} />
                  <FormField
                    id={`${id}-reason`}
                    label={<span className="text-xs">Why it needs {scope.name}</span>}
                    error={reasonError}
                  >
                    {(control) => (
                      <Input
                        {...control}
                        name={reasonField(kind, scope.name)}
                        required
                        maxLength={200}
                        autoComplete="off"
                        className="sm:max-w-md"
                        value={picked[scope.name]}
                        onChange={(e) => setPicked((p) => ({ ...p, [scope.name]: e.target.value }))}
                      />
                    )}
                  </FormField>
                </div>
              )}
            </div>
          );
        })}
      </div>
      <FieldError>{error}</FieldError>
    </FieldSet>
  );
}
