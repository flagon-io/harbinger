"use client";

import { GlobeIcon } from "lucide-react";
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
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { normalDomain } from "@/lib/domains";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { addDomain } from "./actions";

// Adding a domain, for an owner: its own dialog, with an Idempotency-Key, so a retry never adds it twice. Once it's
// added, its row says what record to publish.
export function AddDomainDialog({ workspaceId }: { workspaceId: string }) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  // Where focus goes back to on closing: the field's autoFocus takes it before the dialog notes where it came from.
  const opener = useRef<HTMLButtonElement>(null);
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
    const res = await addDomain(workspaceId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({
        title: `${normalDomain(String(data.get("domain")))} is added`,
        description: "Publish its record, then verify it.",
        type: "success",
      });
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
        <GlobeIcon aria-hidden data-icon="inline-start" />
        Add a domain
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Add a domain</DialogTitle>
              <DialogDescription>
                You&apos;ll get a TXT record to publish at the domain&apos;s DNS. Once it&apos;s there, verify the
                domain.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The domain wasn't added"
              message={failed && formMessage(failed, ["domain"])}
              requestId={failed?.requestId}
            />
            <FormField
              id="domain-name"
              label="Domain"
              description="As your addresses end: example.com, not www.example.com."
              error={errorFor(failed?.errors, "domain")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="domain"
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                  required
                  minLength={4}
                  maxLength={253}
                  placeholder="example.com"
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
                Add domain
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
