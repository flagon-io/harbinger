"use client";

import { PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { ItemFields } from "@/lib/catalog";
import { formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createItem } from "./actions";
import { ItemFieldset } from "./item-fieldset";

/** A new item's form as it opens: a service, priced each in US dollars, tax added on top. */
const blank: ItemFields = {
  kind: "service",
  name: "",
  description: "",
  price: "",
  currency: "USD",
  per: "each",
  duration: "",
  tax_behavior: "exclusive",
  tax_code: "",
  registration_number: "",
  active_ingredient: "",
};

const fields = ["kind", "name", "description", "unit_price", "duration", "tax_behavior"];

// Adding an item to the catalog: what it is, its name, its price per unit, and how long it takes when it's a
// service, in its own dialog, with an Idempotency-Key, so a retry never adds two. Once it's added, its page opens.
export function NewItemDialog({ slug, workspaceId }: { slug: string; workspaceId: string }) {
  const [stamp] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  // Where focus goes back to on closing.
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [values, setValues] = useState(blank);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    // On success the action goes on to the item's page; only what went wrong comes back.
    const res = await createItem(slug, workspaceId, data);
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
          setValues(blank);
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        New item
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>New item</DialogTitle>
              <DialogDescription>
                A service you perform or a product you supply, with its price. You can change any of it later.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The item wasn't added"
              message={failed && formMessage(failed, fields)}
              requestId={failed?.requestId}
            />
            <ItemFieldset
              idPrefix="new-item"
              values={values}
              onChange={(next) => setValues((v) => ({ ...v, ...next }))}
              errors={failed?.errors}
            />
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Add item
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
