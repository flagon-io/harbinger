"use client";

import { useActionState, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { InputGroup, InputGroupAddon, InputGroupInput, InputGroupText } from "@harbinger/ui/components/ui/input-group";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { createWorkspace, type FormState } from "@/app/actions";
import { formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import { slugFrom } from "@/lib/session";

import { tapHeight } from "@/app/(auth)/_auth/auth-frame";

const slugHint = (
  <>
    Lowercase letters, digits and hyphens, 3 to 40. It&apos;s where your workspace lives. Its owners can change it in
    its settings, and the old address keeps working for 90 days.
  </>
);

/** The form while the page is asked for: its fields in their words, and its button, each at its own height. */
export function NewWorkspaceFormSkeleton() {
  return (
    <FieldGroup>
      <FormField label="Name">{() => <Skeleton className={`h-9 w-full ${tapHeight}`} />}</FormField>
      <FormField label="Address" description={slugHint}>
        {() => <Skeleton className={`h-9 w-full ${tapHeight}`} />}
      </FormField>
      <Skeleton className={`h-9 w-full ${tapHeight}`} />
    </FieldGroup>
  );
}

// A workspace's name, and its URL's slug, suggested from the name until it's edited by hand. The slug is shown as
// the URL it makes, on the host you're on, so it's plain that it's a URL being chosen. Drawn in the account pages'
// card (AuthFrame), which carries the page's title.
export function NewWorkspaceForm({ host }: { host: string }) {
  const [state, create, creating] = useActionState<FormState, FormData>(createWorkspace, {});
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const shown = slugEdited ? slug : slugFrom(name);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, state);
  const [stamp] = useIdempotencyKey();

  return (
    <form
      ref={form}
      action={(data) => {
        stamp(data);
        create(data);
      }}
    >
      <FieldGroup>
        <FormField id="name" label="Name" error={state.errors?.name}>
          {(control) => (
            <Input
              {...control}
              autoComplete="off"
              data-1p-ignore
              data-lpignore="true"
              name="name"
              placeholder="Acme Supply"
              maxLength={100}
              required
              // eslint-disable-next-line jsx-a11y/no-autofocus -- the page is this form: focus starts in its first field
              autoFocus
              className={tapHeight}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          )}
        </FormField>
        <FormField id="slug" label="Address" description={slugHint} error={state.errors?.slug}>
          {(control) => (
            <InputGroup className={tapHeight}>
              <InputGroupAddon className="self-stretch rounded-s-md border-e bg-muted pe-3">
                <InputGroupText>{host}/</InputGroupText>
              </InputGroupAddon>
              <InputGroupInput
                {...control}
                autoComplete="off"
                data-1p-ignore
                data-lpignore="true"
                name="slug"
                placeholder="acme"
                minLength={3}
                maxLength={40}
                pattern="[a-z0-9][a-z0-9\-]*[a-z0-9]"
                title="Lowercase letters, digits and hyphens, 3 to 40"
                required
                className="h-full"
                value={shown}
                onChange={(e) => {
                  setSlugEdited(true);
                  setSlug(e.target.value.toLowerCase());
                }}
              />
            </InputGroup>
          )}
        </FormField>
        <FieldError>{formMessage(state, ["name", "slug"])}</FieldError>
        <Button type="submit" className={`w-full ${tapHeight}`} disabled={creating}>
          {creating ? (
            <>
              <Spinner data-icon="inline-start" aria-hidden="true" />
              Creating…
            </>
          ) : (
            "Create workspace"
          )}
        </Button>
      </FieldGroup>
    </form>
  );
}
