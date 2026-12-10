"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldDescription, FieldGroup, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type ListingCategory, MAX_CATEGORIES } from "@/lib/marketplace";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { submitListing } from "./actions";

const FIELDS = ["name", "summary", "description", "categories", "primary_category"];

/**
 * An app's listing, to submit for review: the name and one-line summary its card shows, its description, and its
 * categories, a primary one and up to two more. Once submitted it waits for the install's operator; the page is drawn
 * again from the API, saying so.
 */
export function ListingForm({
  workspaceId,
  appId,
  categories,
  initial,
}: {
  workspaceId: string;
  appId: string;
  categories: readonly ListingCategory[];
  initial: { name: string; summary: string; description: string; categories: string[] };
}) {
  const [stamp] = useIdempotencyKey();
  const [primary, setPrimary] = useState(initial.categories[0] ?? "");
  const [more, setMore] = useState<string[]>(initial.categories.slice(1));
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const extras = more.filter((c) => c !== primary);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await submitListing(workspaceId, appId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "Listing submitted for review", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title="The listing wasn't submitted"
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        <FormField
          id="listing-name"
          label="Name"
          description="Up to 50 characters, its own: never another publisher's name."
          error={errorFor(errors, "name")}
        >
          {(control) => (
            <Input
              {...control}
              name="name"
              required
              maxLength={50}
              autoComplete="off"
              className="sm:max-w-md"
              defaultValue={initial.name}
            />
          )}
        </FormField>
        <FormField
          id="listing-summary"
          label="Summary"
          description="One line of up to 80 characters, with no ending punctuation: shown on its card and in search."
          error={errorFor(errors, "summary")}
        >
          {(control) => (
            <Input
              {...control}
              name="summary"
              required
              maxLength={80}
              autoComplete="off"
              defaultValue={initial.summary}
            />
          )}
        </FormField>
        <FormField
          id="listing-description"
          label="Description"
          description="What it does and for whom, in up to 4,000 characters of Markdown: headings, lists, links and emphasis."
          error={errorFor(errors, "description")}
        >
          {(control) => (
            <Textarea {...control} name="description" maxLength={4000} rows={6} defaultValue={initial.description} />
          )}
        </FormField>
        <FormField
          id="listing-primary-category"
          label="Primary category"
          description="Where it's found first."
          error={errorFor(errors, "categories")}
        >
          {(control) => (
            <NativeSelect
              {...control}
              name="primary_category"
              required
              value={primary}
              onChange={(e) => setPrimary(e.target.value)}
            >
              <NativeSelectOption value="">Choose one</NativeSelectOption>
              {categories.map((c) => (
                <NativeSelectOption key={c.slug} value={c.slug}>
                  {c.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
        <FieldSet>
          <FieldLegend variant="label">More categories</FieldLegend>
          <FieldDescription>Up to {MAX_CATEGORIES - 1} more, where it&apos;s found too. Optional.</FieldDescription>
          <div className="grid gap-2 sm:grid-cols-2">
            {categories
              .filter((c) => c.slug !== primary)
              .map((c) => {
                const id = `listing-category-${c.slug}`;
                const on = extras.includes(c.slug);
                return (
                  <div key={c.slug} className="flex items-center gap-3">
                    <Checkbox
                      id={id}
                      checked={on}
                      disabled={!on && extras.length >= MAX_CATEGORIES - 1}
                      onCheckedChange={(checked) =>
                        setMore((m) => (checked ? [...m, c.slug] : m.filter((s) => s !== c.slug)))
                      }
                    />
                    <Label htmlFor={id} className="font-normal">
                      {c.name}
                    </Label>
                  </div>
                );
              })}
          </div>
          {extras.map((c) => (
            <input key={c} type="hidden" name="categories" value={c} />
          ))}
        </FieldSet>
      </FieldGroup>
      <div>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner data-icon="inline-start" />}
          Submit for review
        </Button>
      </div>
    </form>
  );
}
