"use client";

import { PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { objectKeyFrom } from "@/lib/objects";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createObject } from "./actions";

const FIELDS = ["label", "plural_label", "key", "description", "display_field", "numbering", "fields"];

// Making an object, for owners and admins: what one record is called and what several are, its key (made from its
// name until it's changed), what it's for, and the field that names its records, in its own dialog, with an
// Idempotency-Key, so a retry never makes two. Once it's made, its page opens, to add its fields and records.
export function NewObjectDialog({ slug, workspaceId }: { slug: string; workspaceId: string }) {
  const [stamp] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const [label, setLabel] = useState("");
  const [plural, setPlural] = useState<string>();
  const [key, setKey] = useState<string>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const pluralValue = plural ?? (label.trim() === "" ? "" : `${label.trim()}s`);
  const keyValue = key ?? objectKeyFrom(label);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    // On success the action goes on to the object's page; only what went wrong comes back.
    const res = await createObject(slug, workspaceId, data);
    setPending(false);
    setResult(res);
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        onClick={() => {
          setResult(undefined);
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        New object
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>New object</DialogTitle>
              <DialogDescription>
                A kind of record the workspace keeps, such as a project or an asset. Its records are named by their
                first field; add more fields once it&apos;s made.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The object wasn't made"
              message={failed && formMessage(failed, FIELDS)}
              requestId={failed?.requestId}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField id="object-label" label="Name" error={errorFor(failed?.errors, "label")}>
                {(control) => (
                  <Input
                    {...control}
                    name="label"
                    autoComplete="off"
                    required
                    maxLength={100}
                    placeholder="Project"
                    value={label}
                    onChange={(e) => setLabel(e.target.value)}
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                  />
                )}
              </FormField>
              <FormField id="object-plural" label="Plural name" error={errorFor(failed?.errors, "plural_label")}>
                {(control) => (
                  <Input
                    {...control}
                    name="plural_label"
                    autoComplete="off"
                    required
                    maxLength={100}
                    placeholder="Projects"
                    value={pluralValue}
                    onChange={(e) => setPlural(e.target.value)}
                  />
                )}
              </FormField>
            </div>
            <FormField
              id="object-key"
              label="Key"
              description="How the API and imports name it. Starts with custom., and never changes."
              error={errorFor(failed?.errors, "key")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="key"
                  required
                  maxLength={47}
                  pattern="custom\.[a-z][a-z0-9_]{0,39}"
                  autoCapitalize="none"
                  spellCheck={false}
                  className="font-mono"
                  placeholder="custom.project"
                  value={keyValue}
                  onChange={(e) => setKey(e.target.value.toLowerCase())}
                />
              )}
            </FormField>
            <FormField
              id="object-name-field"
              label="Records are named by"
              description="Its first field, text, and required. Name, unless you choose another, such as Title."
              error={errorFor(failed?.errors, "display_field") ?? errorFor(failed?.errors, "fields")}
            >
              {(control) => (
                <Input {...control} name="name_label" autoComplete="off" maxLength={100} placeholder="Name" />
              )}
            </FormField>
            <FormField
              id="object-description"
              label="Description"
              description="Optional: what it's for."
              error={errorFor(failed?.errors, "description")}
            >
              {(control) => <Textarea {...control} name="description" maxLength={500} rows={2} />}
            </FormField>
            <FormField
              id="object-numbering"
              label="Number format"
              description="Optional: numbers its records, such as PRJ-{n:4} for PRJ-0001."
              error={errorFor(failed?.errors, "numbering")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="numbering"
                  autoComplete="off"
                  spellCheck={false}
                  maxLength={100}
                  className="font-mono"
                  placeholder="PRJ-{n:4}"
                />
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Create object
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
