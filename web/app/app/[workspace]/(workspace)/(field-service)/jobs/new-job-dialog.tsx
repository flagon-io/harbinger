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
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Item } from "@/lib/catalog";
import { errorFor, formMessage } from "@/lib/forms";
import { addressLine, type Customer, type Place } from "@/lib/jobs";
import { formatRate } from "@/lib/money";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createJob, customerPlaces, jobChoices } from "./actions";

const fields = ["summary", "notes", "customer_id", "place_id", "lines"];

/** What the form offers, once it's asked: the customers, and the catalog's active items. */
type Choices = { customers: Customer[]; items: Item[] };

// Adding a job: who it's for, then one of their places, what it is, anything the technician should know, and what it
// sells from the catalog, in its own dialog, with an Idempotency-Key, so a retry never adds two. The customers and the
// catalog are asked for as it opens, a customer's places once they're chosen. Once it's added, its page opens, to book
// its visit there.
export function NewJobDialog({ slug, workspaceId }: { slug: string; workspaceId: string }) {
  const [stamp] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  // Where focus goes back to on closing.
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [choices, setChoices] = useState<Choices>();
  const [places, setPlaces] = useState<Place[]>();
  const [customer, setCustomer] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function begin() {
    setResult(undefined);
    setCustomer("");
    setPlaces(undefined);
    setChosen([]);
    setOpen(true);
    const res = await jobChoices(workspaceId);
    if (res.ok) {
      setChoices({ customers: res.customers, items: res.items });
    } else {
      setResult(res);
    }
  }

  async function choose(customerId: string) {
    setCustomer(customerId);
    setPlaces(undefined);
    if (customerId === "") {
      return;
    }
    const res = await customerPlaces(workspaceId, customerId);
    if (res.ok) {
      setPlaces(res.places);
    } else {
      setResult(res);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    for (const item of chosen) {
      data.append("item_id", item);
    }
    stamp(data);
    setPending(true);
    // On success the action goes on to the job's page; only what went wrong comes back.
    const res = await createJob(slug, workspaceId, data);
    setPending(false);
    setResult(res);
  }

  return (
    <>
      <Button ref={opener} size="sm" onClick={begin}>
        <PlusIcon aria-hidden data-icon="inline-start" />
        New job
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4" aria-busy={!choices}>
            <DialogHeader>
              <DialogTitle>New job</DialogTitle>
              <DialogDescription>
                Work for a customer at one of their places. Book its visit on its page once it&apos;s added.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The job wasn't added"
              message={failed && formMessage(failed, fields)}
              requestId={failed?.requestId}
            />
            {!choices ? (
              !failed && (
                <p className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Spinner aria-hidden />
                  Loading the customers and the catalog…
                </p>
              )
            ) : choices.customers.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>No customers yet</EmptyTitle>
                  <EmptyDescription>
                    Add a customer and one of their places in the Customers app first.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <>
                <FormField id="new-job-customer" label="Customer" error={errorFor(failed?.errors, "customer_id")}>
                  {(control) => (
                    <NativeSelect
                      {...control}
                      name="customer_id"
                      required
                      value={customer}
                      onChange={(e) => choose(e.target.value)}
                      className="w-full"
                    >
                      <NativeSelectOption value="">Choose a customer</NativeSelectOption>
                      {choices.customers.map((c) => (
                        <NativeSelectOption key={c.id} value={c.id}>
                          {c.name}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  )}
                </FormField>
                <FormField
                  id="new-job-place"
                  label="Place"
                  description={
                    customer === ""
                      ? "Choose the customer first."
                      : places?.length === 0
                        ? "This customer has no places yet: add one in the Customers app."
                        : undefined
                  }
                  error={errorFor(failed?.errors, "place_id")}
                >
                  {(control) => (
                    <NativeSelect
                      {...control}
                      key={places ? customer : ""}
                      name="place_id"
                      required
                      disabled={!places || places.length === 0}
                      defaultValue={places?.length === 1 ? places[0].id : ""}
                      className="w-full"
                    >
                      <NativeSelectOption value="">
                        {places ? "Choose a place" : "No customer chosen"}
                      </NativeSelectOption>
                      {places?.map((p) => (
                        <NativeSelectOption key={p.id} value={p.id}>
                          {p.label ? `${p.label}: ${addressLine(p.address)}` : addressLine(p.address)}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  )}
                </FormField>
                <FormField id="new-job-summary" label="Summary" error={errorFor(failed?.errors, "summary")}>
                  {(control) => (
                    <Input
                      {...control}
                      name="summary"
                      required
                      maxLength={200}
                      autoComplete="off"
                      placeholder="Spring tune-up, upstairs unit"
                    />
                  )}
                </FormField>
                <FormField
                  id="new-job-notes"
                  label="Notes"
                  description="Optional: anything the technician should know."
                  error={errorFor(failed?.errors, "notes")}
                >
                  {(control) => <Textarea {...control} name="notes" maxLength={10000} rows={3} />}
                </FormField>
                {choices.items.length > 0 && (
                  <FieldSet>
                    <FieldLegend variant="label">What it sells</FieldLegend>
                    <FieldDescription>
                      Optional: one of each, at its price now. Change how many on the job&apos;s page.
                    </FieldDescription>
                    <FieldGroup data-slot="checkbox-group" className="max-h-48 overflow-y-auto">
                      {choices.items.map((item) => (
                        <Field key={item.id} orientation="horizontal">
                          <Checkbox
                            id={`new-job-item-${item.id}`}
                            checked={chosen.includes(item.id)}
                            onCheckedChange={(on) =>
                              setChosen((c) => (on ? [...c, item.id] : c.filter((id) => id !== item.id)))
                            }
                          />
                          <FieldLabel htmlFor={`new-job-item-${item.id}`}>
                            {item.name}
                            <span className="text-muted-foreground">{formatRate(item.unit_price)}</span>
                          </FieldLabel>
                        </Field>
                      ))}
                    </FieldGroup>
                  </FieldSet>
                )}
              </>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending || !choices || choices.customers.length === 0}>
                {pending && <Spinner aria-hidden />}
                Add job
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
