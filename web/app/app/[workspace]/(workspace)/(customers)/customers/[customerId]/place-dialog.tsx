"use client";

import { MapPinPlusIcon } from "lucide-react";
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
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { AddressCapture } from "@/app/[workspace]/(workspace)/_places/address-capture";
import type { Place } from "@/lib/customers";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { savePlace } from "../actions";

const FIELDS = ["label", "address", "point", "notes"];

// A customer's place, added or changed in its own dialog: what it's called, its address, found as it's typed or typed
// in, in its country's shape, where it is on the map with a pin where to go in, and notes for whoever goes there.
// Added with an Idempotency-Key, so a retry never adds two.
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
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const id = place ? `place-${place.id}` : "place-new";
  // A person's pin is the place's own; a point from its address isn't, and stays the address's to move.
  const pin = place?.point_source === "person_pin" && place.point ? place.point : undefined;

  function start() {
    setResult(undefined);
    setOpen(true);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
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
            <AddressCapture
              id={id}
              workspaceId={workspaceId}
              initial={place?.address}
              defaultCountry={defaultCountry}
              initialPin={pin}
              errors={errors}
            />
            <input type="hidden" name="had_pin" value={pin ? "1" : "0"} />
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
