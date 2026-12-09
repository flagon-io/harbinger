"use client";

import { useActionState, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { InputGroup, InputGroupAddon, InputGroupInput, InputGroupText } from "@harbinger/ui/components/ui/input-group";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { createWorkspace, type FormState } from "@/app/actions";
import type { PlanChoice } from "@/lib/api";
import { formMessage } from "@/lib/forms";
import { planCard, type PlanId } from "@/lib/plans";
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

// A workspace's name, and its URL's slug under it, suggested from the name until it's edited by hand. The slug is
// shown as the URL it makes, on the host you're on, so it's plain that it's a URL being chosen. Then, where the install
// bills its workspaces (choices isn't empty), its plan, as cards to choose between, chosen to start as the address
// asked or the first open to you; one that isn't open to you says why. One button, which says what it'll do: make the
// workspace, or make it and go on to add a card.
export function NewWorkspaceForm({
  host,
  choices,
  chosen,
}: {
  host: string;
  choices: readonly PlanChoice[];
  chosen: PlanId | null;
}) {
  const [state, create, creating] = useActionState<FormState, FormData>(createWorkspace, {});
  const [name, setName] = useState(state.values?.name ?? "");
  const [slug, setSlug] = useState(state.values?.slug ?? "");
  const [slugEdited, setSlugEdited] = useState(Boolean(state.values?.slug));
  const [plan, setPlan] = useState<PlanId | null>(chosen);
  const shown = slugEdited ? slug : slugFrom(name);
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, state);
  const [stamp] = useIdempotencyKey();
  const needsCard = choices.find((c) => c.id === plan)?.needs_payment_method ?? false;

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
        {choices.length > 0 && (
          <PlanChoices choices={choices} value={plan} onChange={setPlan} error={state.errors?.plan} />
        )}
        <FieldError>{formMessage(state, ["name", "slug", "plan"])}</FieldError>
        <Button type="submit" className={`w-full ${tapHeight}`} disabled={creating || (choices.length > 0 && !plan)}>
          {creating ? (
            <>
              <Spinner data-icon="inline-start" aria-hidden="true" />
              Creating…
            </>
          ) : needsCard ? (
            "Create and add a card"
          ) : (
            "Create workspace"
          )}
        </Button>
      </FieldGroup>
    </form>
  );
}

// The plans, as cards to choose between: each its name and price, a line on what it is, and its key numbers. One
// that isn't open to you is shown, disabled, saying why, so it's plain what there is and why you can't have it.
function PlanChoices({
  choices,
  value,
  onChange,
  error,
}: {
  choices: readonly PlanChoice[];
  value: PlanId | null;
  onChange: (plan: PlanId) => void;
  error?: string;
}) {
  return (
    <FieldSet>
      <FieldLegend variant="label">Plan</FieldLegend>
      <RadioGroup
        name="plan"
        value={value}
        onValueChange={(v) => onChange(v as PlanId)}
        aria-invalid={error ? true : undefined}
        className="grid gap-3 sm:grid-cols-2"
      >
        {choices.map((choice) => {
          const card = planCard(choice.id);
          const id = `plan-${choice.id}`;
          return (
            <FieldLabel
              key={choice.id}
              htmlFor={id}
              className="w-full cursor-pointer items-start gap-3 rounded-lg border p-4 font-normal has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-disabled:cursor-not-allowed has-disabled:opacity-60 has-data-checked:border-brand has-data-checked:bg-transparent has-data-checked:ring-2 has-data-checked:ring-brand/30 dark:has-data-checked:bg-transparent"
            >
              <RadioGroupItem id={id} value={choice.id} disabled={!choice.available} className="mt-0.5" />
              <span className="flex min-w-0 flex-col gap-1.5">
                <span className="flex flex-wrap items-baseline gap-x-2">
                  <span className="text-sm font-medium">{card.name}</span>
                  <span className="text-sm text-muted-foreground">
                    <span className="font-medium text-foreground tabular-nums">{card.price}</span> {card.priceNote}
                  </span>
                </span>
                <span className="text-sm text-muted-foreground">{choice.available ? card.summary : choice.reason}</span>
                <ul className="flex flex-col gap-0.5 text-xs text-muted-foreground">
                  {card.facts.map((fact) => (
                    <li key={fact}>{fact}</li>
                  ))}
                </ul>
              </span>
            </FieldLabel>
          );
        })}
      </RadioGroup>
      {error && <FieldError>{error}</FieldError>}
    </FieldSet>
  );
}
