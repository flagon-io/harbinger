"use client";

import { PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Field, FieldContent, FieldDescription, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type FieldType, keyFrom } from "@/lib/objects";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { addField } from "../actions";

const FIELDS = ["label", "key", "type", "description", "required", "filterable", "settings"];

// Adding a field to an object, for owners and admins: its name, its key (made from its name until it's changed), its
// type, from those the API lets a field be defined with, and what that type needs (a select's choices, money's
// currency), in its own dialog, with an Idempotency-Key, so a retry never adds it twice.
export function AddFieldDialog({
  workspaceId,
  objectKey,
  types,
}: {
  workspaceId: string;
  objectKey: string;
  types: FieldType[];
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const [label, setLabel] = useState("");
  const [key, setKey] = useState<string>();
  const [type, setType] = useState(types[0]?.type ?? "text");
  const [required, setRequired] = useState(false);
  const [filterable, setFilterable] = useState(true);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const chosen = types.find((t) => t.type === type);

  function reset() {
    setResult(undefined);
    setLabel("");
    setKey(undefined);
    setType(types[0]?.type ?? "text");
    setRequired(false);
    setFilterable(true);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await addField(workspaceId, objectKey, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({ title: `${String(data.get("label"))} is added`, type: "success" });
    }
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        onClick={() => {
          reset();
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        Add field
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Add field</DialogTitle>
              <DialogDescription>
                Something every record can hold. Its key never changes; its name can.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The field wasn't added"
              message={failed && formMessage(failed, FIELDS)}
              requestId={failed?.requestId}
            />
            <FormField id="field-label" label="Name" error={errorFor(failed?.errors, "label")}>
              {(control) => (
                <Input
                  {...control}
                  name="label"
                  autoComplete="off"
                  required
                  maxLength={100}
                  placeholder="Due date"
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            <FormField
              id="field-key"
              label="Key"
              description="Lowercase letters, digits and underscores; unique in the object."
              error={errorFor(failed?.errors, "key")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="key"
                  required
                  maxLength={40}
                  pattern="[a-z][a-z0-9_]{0,39}"
                  autoCapitalize="none"
                  spellCheck={false}
                  className="font-mono"
                  placeholder="due_date"
                  value={key ?? keyFrom(label)}
                  onChange={(e) => setKey(e.target.value.toLowerCase())}
                />
              )}
            </FormField>
            <FormField
              id="field-type"
              label="Type"
              description={chosen?.description}
              error={errorFor(failed?.errors, "type")}
            >
              {(control) => (
                <NativeSelect {...control} name="type" value={type} onChange={(e) => setType(e.target.value)}>
                  {types.map((t) => (
                    <NativeSelectOption key={t.type} value={t.type}>
                      {t.label}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            {type === "select" && (
              <FormField
                id="field-options"
                label="Choices"
                description="One a line, in the order they're offered."
                error={errorFor(failed?.errors, "settings")}
              >
                {(control) => (
                  <Textarea {...control} name="options" required rows={4} placeholder={"New\nIn progress\nDone"} />
                )}
              </FormField>
            )}
            {type === "money" && (
              <FormField
                id="field-currency"
                label="Currency"
                description="Its three-letter code, such as USD or EUR."
                error={errorFor(failed?.errors, "settings")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="currency"
                    required
                    minLength={3}
                    maxLength={3}
                    pattern="[A-Za-z]{3}"
                    autoCapitalize="characters"
                    spellCheck={false}
                    defaultValue="USD"
                    className="w-24 font-mono uppercase"
                  />
                )}
              </FormField>
            )}
            <FormField
              id="field-description"
              label="Description"
              description="Optional: what it's for."
              error={errorFor(failed?.errors, "description")}
            >
              {(control) => <Textarea {...control} name="description" maxLength={500} rows={2} />}
            </FormField>
            <Field orientation="horizontal">
              <Checkbox
                id="field-required"
                name="required"
                checked={required}
                onCheckedChange={(checked) => setRequired(checked)}
              />
              <FieldContent>
                <FieldLabel htmlFor="field-required">Required</FieldLabel>
                <FieldDescription>Every new record must have it.</FieldDescription>
              </FieldContent>
            </Field>
            {chosen?.filterable && (
              <Field orientation="horizontal">
                <Checkbox
                  id="field-filterable"
                  name="filterable"
                  checked={filterable}
                  onCheckedChange={(checked) => setFilterable(checked)}
                />
                <FieldContent>
                  <FieldLabel htmlFor="field-filterable">Filter and sort by it</FieldLabel>
                  <FieldDescription>Lists and saved views can filter and sort their records by it.</FieldDescription>
                </FieldContent>
              </Field>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Add field
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
