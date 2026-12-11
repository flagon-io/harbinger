"use client";

import { PackageIcon, PlusIcon, WrenchIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import type { Item } from "@/lib/catalog";
import { errorFor, formMessage } from "@/lib/forms";
import { formatQuantity, formatTotals, isOpen, type Job, type JobLine } from "@/lib/jobs";
import { formatAmount, formatRate } from "@/lib/money";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { addLine, removeLine, setLineQuantity } from "../actions";
import { toastFailure } from "../toast-failure";

// The job's lines: each item it sells, how many, at the price it had when it was added, and what that comes to, with
// the totals under them. While the job's open, each line's quantity changes and a line comes off, and an item from the
// catalog is added, each against the version the page was drawn with. The page draws them again for each version.
export function JobLines({ workspaceId, job, items }: { workspaceId: string; job: Job; items: Item[] }) {
  const open = isOpen(job.status);
  return (
    <div className="flex flex-col gap-4">
      {job.lines.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No lines yet</EmptyTitle>
            <EmptyDescription>Add the services and products the job sells, from the catalog.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <SettingsList label="Lines">
          {job.lines.map((line) => (
            <LineRow key={line.id} workspaceId={workspaceId} job={job} line={line} open={open} />
          ))}
        </SettingsList>
      )}
      <p className="flex justify-between border-t pt-3 text-sm font-medium">
        <span>Total</span>
        <span>{formatTotals(job.totals)}</span>
      </p>
      {open && <AddLine workspaceId={workspaceId} job={job} items={items} />}
    </div>
  );
}

function LineRow({ workspaceId, job, line, open }: { workspaceId: string; job: Job; line: JobLine; open: boolean }) {
  const [pending, setPending] = useState(false);
  const [quantity, setQuantity] = useState(line.quantity.value);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await setLineQuantity(workspaceId, job.id, job.version, line.id, quantity);
    setPending(false);
    if (!res.ok) {
      toastFailure({ ...res, message: res.errors?.quantity ?? res.message }, "The quantity didn't change");
      return;
    }
    toast.add({ title: `${line.name} is changed`, type: "success" });
  }

  async function remove() {
    setPending(true);
    const res = await removeLine(workspaceId, job.id, job.version, line.id);
    setPending(false);
    if (!res.ok) {
      toastFailure(res, "The line wasn't removed");
      return;
    }
    toast.add({ title: `${line.name} is removed`, type: "success" });
  }

  return (
    <ListRow
      icon={line.kind === "service" ? <WrenchIcon /> : <PackageIcon />}
      title={line.name}
      description={
        <>
          {formatQuantity(line.quantity)} at {formatRate(line.unit_price)} · {formatAmount(line.amount)}
        </>
      }
      actions={
        open && (
          <>
            <form onSubmit={save} className="flex items-center gap-2">
              <label htmlFor={`quantity-${line.id}`} className="sr-only">
                How many {line.name}
              </label>
              <Input
                id={`quantity-${line.id}`}
                name="quantity"
                inputMode="decimal"
                autoComplete="off"
                required
                value={quantity}
                onChange={(e) => setQuantity(e.target.value)}
                className="w-20"
              />
              <Button
                type="submit"
                variant="outline"
                size="sm"
                disabled={pending || quantity.trim() === line.quantity.value}
                aria-label={`Save how many ${line.name}`}
              >
                Save
              </Button>
            </form>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={pending}
              onClick={remove}
              aria-label={`Remove ${line.name}`}
            >
              {pending && <Spinner aria-hidden />}
              Remove
            </Button>
          </>
        )
      }
    />
  );
}

function AddLine({ workspaceId, job, items }: { workspaceId: string; job: Job; items: Item[] }) {
  const [stamp, renew] = useIdempotencyKey();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await addLine(workspaceId, job.id, job.version, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      toast.add({ title: "The line is added", type: "success" });
    }
  }

  if (items.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyTitle>No items to add</EmptyTitle>
          <EmptyDescription>
            The catalog has no active items: add the services and products you sell there first.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title="The line wasn't added"
        message={failed && formMessage(failed, ["item_id", "quantity"])}
        requestId={failed?.requestId}
      />
      <div className="flex flex-wrap items-end gap-2">
        <FormField id="add-line-item" label="Item" error={errorFor(failed?.errors, "item_id")}>
          {(control) => (
            <NativeSelect {...control} name="item_id" required defaultValue="" className="w-full sm:w-72">
              <NativeSelectOption value="">Choose an item</NativeSelectOption>
              {items.map((item) => (
                <NativeSelectOption key={item.id} value={item.id}>
                  {item.name}, {formatRate(item.unit_price)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
        <FormField id="add-line-quantity" label="Quantity" error={errorFor(failed?.errors, "quantity")}>
          {(control) => (
            <Input
              {...control}
              name="quantity"
              inputMode="decimal"
              autoComplete="off"
              placeholder="1"
              className="w-24"
            />
          )}
        </FormField>
        <Button type="submit" variant="outline" disabled={pending}>
          {pending ? <Spinner aria-hidden /> : <PlusIcon aria-hidden data-icon="inline-start" />}
          Add line
        </Button>
      </div>
    </form>
  );
}
