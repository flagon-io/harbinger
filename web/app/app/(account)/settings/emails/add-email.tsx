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

import type { Email } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { FailedAlert } from "../_settings/failed-alert";
import { useStepUp } from "../_settings/step-up";
import { type AddEmailResult, addEmail } from "./actions";
import { VerifyDialog } from "./verify-dialog";

// Adding an address: its own dialog, then straight on to the code emailed to it (VerifyDialog). It confirms it's you
// first when the API asks, and sends an Idempotency-Key, so a retry never adds it twice (a fresh one after
// confirming). disabled when there are as many addresses as anyone may have.
export function AddEmail({ disabled = false }: { disabled?: boolean }) {
  const withStepUp = useStepUp();
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<AddEmailResult>();
  const [added, setAdded] = useState<Email>();
  const form = useRef<HTMLFormElement>(null);
  // Where focus goes back to on closing (the field's autoFocus takes it before the dialog notes where it came from),
  // unless the address was added: then the verify dialog has it, and gives it back here itself.
  const opener = useRef<HTMLButtonElement>(null);
  const handedOn = useRef(false);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    const res = await withStepUp((attempt) => {
      if (attempt > 0) {
        renew();
      }
      stamp(data);
      return addEmail(data);
    });
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      handedOn.current = true;
      setOpen(false);
      setAdded(res.email);
    }
  }

  return (
    <>
      <Button
        size="sm"
        ref={opener}
        disabled={disabled}
        onClick={() => {
          handedOn.current = false;
          setResult(undefined);
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        Add an address
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={() => (handedOn.current ? false : opener.current)}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Add an address</DialogTitle>
              <DialogDescription>
                We&apos;ll email it a code to prove it&apos;s yours. Once it&apos;s verified, it signs you in too.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The address wasn't added"
              message={failed && formMessage(failed, ["email"])}
              requestId={failed?.requestId}
            />
            <FormField id="add-email" label="Email" error={errorFor(failed?.errors, "email")}>
              {(control) => (
                <Input
                  {...control}
                  type="email"
                  name="email"
                  autoComplete="email"
                  required
                  maxLength={254}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Send code
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      {added && (
        <VerifyDialog key={added.id} email={added} open onOpenChange={() => setAdded(undefined)} finalFocus={opener} />
      )}
    </>
  );
}
