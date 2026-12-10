"use client";

import { PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { type ControlProps, FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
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
import { Field, FieldContent, FieldDescription, FieldError, FieldLabel } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type ObjectField, formErrorNames, inputName } from "@/lib/objects";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createRecord } from "../actions";

// Making a record of an object, for any member: a control for each of its fields, of the kind its type takes, in its
// own dialog, with an Idempotency-Key, so a retry never makes two. Each error the API names a field for is shown on
// that field's control.
export function NewRecordDialog({
  workspaceId,
  objectKey,
  label,
  fields,
}: {
  workspaceId: string;
  objectKey: string;
  label: string;
  fields: ObjectField[];
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const lower = label.toLowerCase();

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await createRecord(workspaceId, objectKey, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({ title: `The ${lower} is saved`, type: "success" });
    }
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
        New {lower}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>New {lower}</DialogTitle>
              <DialogDescription>Fill in what you know; only the required fields must have a value.</DialogDescription>
            </DialogHeader>
            <FailedAlert
              title={`The ${lower} wasn't saved`}
              message={failed && formMessage(failed, formErrorNames(fields))}
              requestId={failed?.requestId}
            />
            <div className="flex max-h-[60vh] flex-col gap-4 overflow-y-auto p-0.5">
              {fields.map((field) => (
                <RecordField key={field.key} field={field} error={errorFor(failed?.errors, inputName(field))} />
              ))}
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Save {lower}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

// One field's control, of the kind its type takes: a yes-or-no is a checkbox beside its label; everything else is a
// labeled control, with the field's description under it.
function RecordField({ field, error }: { field: ObjectField; error?: string }) {
  const id = `record-${field.key}`;
  const name = inputName(field);
  if (field.type === "boolean") {
    return (
      <Field orientation="horizontal" data-invalid={Boolean(error)}>
        <Checkbox id={id} name={name} aria-invalid={error ? true : undefined} />
        <FieldContent>
          <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
          {field.description && <FieldDescription>{field.description}</FieldDescription>}
          <FieldError>{error}</FieldError>
        </FieldContent>
      </Field>
    );
  }
  const currency = field.settings?.currency;
  return (
    <FormField
      id={id}
      label={
        <>
          {field.label}
          {!field.required && <span className="font-normal text-muted-foreground">(optional)</span>}
        </>
      }
      description={field.description}
      error={error}
    >
      {(control) =>
        field.type === "money" ? (
          <div className="flex items-center gap-2">
            <Input
              {...control}
              name={`${name}.amount`}
              required={field.required}
              inputMode="decimal"
              pattern="-?[0-9]+(\.[0-9]+)?"
              placeholder="0.00"
              className="sm:max-w-48"
            />
            <span className="font-mono text-sm text-muted-foreground">{currency}</span>
            <input type="hidden" name={`${name}.currency`} value={currency ?? ""} />
          </div>
        ) : (
          <Control field={field} name={name} control={control} />
        )
      }
    </FormField>
  );
}

function Control({ field, name, control }: { field: ObjectField; name: string; control: ControlProps }) {
  const common = { ...control, name, required: field.required };
  switch (field.type) {
    case "long_text":
      return <Textarea {...common} rows={3} />;
    case "select":
      return (
        <NativeSelect {...common} defaultValue="">
          <NativeSelectOption value="" disabled={field.required}>
            {field.required ? "Choose one" : "None"}
          </NativeSelectOption>
          {(field.settings?.options ?? [])
            .filter((o) => !o.archived)
            .map((o) => (
              <NativeSelectOption key={o.key} value={o.key}>
                {o.label}
              </NativeSelectOption>
            ))}
        </NativeSelect>
      );
    case "number":
      return <Input {...common} type="number" step="any" inputMode="decimal" className="sm:max-w-48" />;
    case "decimal":
      return (
        <Input
          {...common}
          inputMode="decimal"
          pattern="-?[0-9]+(\.[0-9]+)?"
          placeholder="0.00"
          className="sm:max-w-48"
        />
      );
    case "date":
      return <Input {...common} type="date" className="sm:max-w-48" />;
    case "email":
      return <Input {...common} type="email" autoComplete="off" spellCheck={false} />;
    case "phone":
      return <Input {...common} type="tel" autoComplete="off" />;
    case "url":
      return <Input {...common} type="url" spellCheck={false} placeholder="https://" />;
    default:
      return <Input {...common} autoComplete="off" />;
  }
}
