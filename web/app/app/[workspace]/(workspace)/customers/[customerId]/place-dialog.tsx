"use client";

import { MapPinPlusIcon, PlusIcon, XIcon } from "lucide-react";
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
import { FieldError, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { COUNTRIES, MAX_ADDRESS_LINES, type Place } from "@/lib/customers";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { savePlace } from "../actions";

const FIELDS = ["label", "address", "notes"];

// A customer's place, added or changed in its own dialog: what it's called, its address in its country's shape (the
// country, then lines, then the town, region and postal code, the last two optional, as they are in much of the
// world), and notes for whoever goes there. Added with an Idempotency-Key, so a retry never adds two.
export function PlaceDialog({
  workspaceId,
  customerId,
  place,
  defaultCountry,
  titleId,
}: {
  workspaceId: string;
  customerId: string;
  /** the place being changed; none to add one */
  place?: Place;
  /** a new place's country: the one the customer's last place is in, or the United States */
  defaultCountry?: string;
  /** the row's title's id, which names the Edit button with it */
  titleId?: string;
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [lines, setLines] = useState<{ key: number; value: string }[]>([]);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const id = place ? `place-${place.id}` : "place-new";

  function start() {
    const initial = place?.address.lines.length ? place.address.lines : [""];
    setLines(initial.map((value, key) => ({ key, value })));
    setResult(undefined);
    setOpen(true);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    if (!place) {
      stamp(data);
    }
    setPending(true);
    const res = await savePlace(workspaceId, customerId, place?.id, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({ title: place ? "The place is saved" : "The place is added", type: "success" });
    }
  }

  return (
    <>
      {place ? (
        <Button
          ref={opener}
          id={`${id}-edit`}
          variant="outline"
          size="sm"
          aria-labelledby={titleId ? `${id}-edit ${titleId}` : undefined}
          onClick={start}
        >
          Edit
        </Button>
      ) : (
        <Button ref={opener} size="sm" onClick={start}>
          <MapPinPlusIcon aria-hidden data-icon="inline-start" />
          Add a place
        </Button>
      )}
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{place ? `Edit ${place.label}` : "Add a place"}</DialogTitle>
              <DialogDescription>
                Where work happens for this customer: a home, an office, a site. Its billing address is kept apart.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title={place ? "The place wasn't saved" : "The place wasn't added"}
              message={failed && formMessage(failed, FIELDS)}
              requestId={failed?.requestId}
            />
            <FormField
              id={`${id}-label`}
              label="Name"
              description="Such as Main office or Home."
              error={errorFor(errors, "label")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="label"
                  required
                  maxLength={100}
                  autoComplete="off"
                  defaultValue={place?.label}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            <FormField id={`${id}-country`} label="Country" error={errorFor(errors, "address.country")}>
              {(control) => (
                <NativeSelect
                  {...control}
                  name="country"
                  required
                  autoComplete="country"
                  defaultValue={place?.address.country ?? defaultCountry ?? "US"}
                >
                  {COUNTRIES.map((c) => (
                    <NativeSelectOption key={c.code} value={c.code}>
                      {c.name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            <FieldSet className="gap-3">
              <FieldLegend variant="label">Address lines</FieldLegend>
              <ul className="flex flex-col gap-2">
                {lines.map((line, i) => (
                  <li key={line.key} className="flex items-center gap-2">
                    <label htmlFor={`${id}-line-${line.key}`} className="sr-only">
                      Address line {i + 1}
                    </label>
                    <Input
                      id={`${id}-line-${line.key}`}
                      name="line"
                      required={i === 0}
                      maxLength={200}
                      autoComplete={i < 3 ? `address-line${i + 1}` : "off"}
                      value={line.value}
                      onChange={(e) =>
                        setLines((all) => all.map((l) => (l.key === line.key ? { ...l, value: e.target.value } : l)))
                      }
                      aria-invalid={i === 0 && errorFor(errors, "address.lines") ? true : undefined}
                      aria-describedby={i === 0 && errorFor(errors, "address.lines") ? `${id}-lines-error` : undefined}
                      className="min-w-0 flex-1"
                    />
                    {i > 0 && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={`Remove address line ${i + 1}`}
                        onClick={() => setLines((all) => all.filter((l) => l.key !== line.key))}
                      >
                        <XIcon aria-hidden />
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
              <FieldError id={`${id}-lines-error`}>{errorFor(errors, "address.lines")}</FieldError>
              {lines.length < MAX_ADDRESS_LINES && (
                <div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      setLines((all) => [...all, { key: Math.max(-1, ...all.map((l) => l.key)) + 1, value: "" }])
                    }
                  >
                    <PlusIcon aria-hidden data-icon="inline-start" />
                    Add a line
                  </Button>
                </div>
              )}
            </FieldSet>
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField id={`${id}-locality`} label="Town or city" error={errorFor(errors, "address.locality")}>
                {(control) => (
                  <Input
                    {...control}
                    name="locality"
                    maxLength={200}
                    autoComplete="address-level2"
                    defaultValue={place?.address.locality ?? ""}
                  />
                )}
              </FormField>
              <FormField
                id={`${id}-region`}
                label="State, province or region"
                error={errorFor(errors, "address.region")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="region"
                    maxLength={200}
                    autoComplete="address-level1"
                    defaultValue={place?.address.region ?? ""}
                  />
                )}
              </FormField>
              <FormField id={`${id}-postal-code`} label="Postal code" error={errorFor(errors, "address.postal_code")}>
                {(control) => (
                  <Input
                    {...control}
                    name="postal_code"
                    maxLength={40}
                    autoComplete="postal-code"
                    defaultValue={place?.address.postal_code ?? ""}
                  />
                )}
              </FormField>
            </div>
            <FormField
              id={`${id}-notes`}
              label="Notes"
              description="Optional: how to get in, where to park, who to ask for."
              error={errorFor(errors, "notes")}
            >
              {(control) => (
                <Textarea {...control} name="notes" maxLength={2000} rows={3} defaultValue={place?.notes ?? ""} />
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {place ? "Save" : "Add place"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
