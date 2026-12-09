"use client";

import { useActionState, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { FieldError, FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { InputGroup, InputGroupAddon, InputGroupInput, InputGroupText } from "@harbinger/ui/components/ui/input-group";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { SkeletonText } from "@harbinger/ui/components/loading";

import { createWorkspace, type FormState } from "@/app/actions";
import { formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import { slugFrom } from "@/lib/session";

const slugHint = (
  <>
    Lowercase letters, digits and hyphens, 3 to 40. It&apos;s where your workspace lives, and links to it rely on it, so
    it can&apos;t change later.
  </>
);

/**
 * The form while it's asked whether this is your first workspace: the same card, its title and line as skeletons in
 * their type (the first workspace's, the longer: three lines, four on a phone), its fields in their words, and its
 * button.
 */
export function NewWorkspaceFormSkeleton() {
  return (
    <Card className="w-full max-w-md">
      <CardHeader>
        <SkeletonText className="w-64 font-display text-2xl" />
        <div className="text-sm">
          <SkeletonText className="w-full" />
          <SkeletonText className="w-full" />
          <SkeletonText className="w-full sm:hidden" />
          <SkeletonText className="w-1/2" />
        </div>
      </CardHeader>
      <CardContent>
        <FieldGroup>
          <FormField label="Name">{() => <Skeleton className="h-9 w-full" />}</FormField>
          <FormField label="Workspace URL" description={slugHint}>
            {() => <Skeleton className="h-9 w-full" />}
          </FormField>
          <Skeleton className="h-9 w-full" />
        </FieldGroup>
      </CardContent>
    </Card>
  );
}

// A workspace's name, and its URL's slug, suggested from the name until it's edited by hand. The slug is shown as
// the URL it makes, on the host you're on, so it's plain that it's a URL being chosen.
export function NewWorkspaceForm({ first, host }: { first: boolean; host: string }) {
  const [state, create, creating] = useActionState<FormState, FormData>(createWorkspace, {});
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const shown = slugEdited ? slug : slugFrom(name);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, state);
  const [stamp] = useIdempotencyKey();

  return (
    <Card className="w-full max-w-md">
      <CardHeader>
        {/* The page's heading: the card is all there is on it. */}
        <CardTitle className="font-display text-2xl">
          <h1>{first ? "Make your first workspace" : "New workspace"}</h1>
        </CardTitle>
        <CardDescription>
          {first
            ? "Everything in Harbinger happens in a workspace: a business's people, data and settings. Make yours, or ask to be invited to one."
            : "A workspace is where a business works: its people, its data, its settings. You can belong to several."}
        </CardDescription>
      </CardHeader>
      <CardContent>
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
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              )}
            </FormField>
            <FormField id="slug" label="Workspace URL" description={slugHint} error={state.errors?.slug}>
              {(control) => (
                <InputGroup>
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
            <Button type="submit" disabled={creating}>
              {creating ? "Creating…" : "Create workspace"}
            </Button>
          </FieldGroup>
        </form>
      </CardContent>
    </Card>
  );
}
