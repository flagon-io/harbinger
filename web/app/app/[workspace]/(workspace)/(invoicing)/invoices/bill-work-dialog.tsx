"use client";

import { ReceiptTextIcon } from "lucide-react";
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
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { batchBody, batchSentence } from "@/lib/invoicing";
import { errorFor, formMessage } from "@/lib/forms";

import { billWork } from "./actions";

const FIELDS = ["from", "until", "issue"];

// Billing done work: an invoice for each job done in a span and not yet invoiced, each a draft, or issued as it's made
// when asked. Each job is billed once, however often this is run, so running it again over the same span makes
// nothing new. The span's first and last days are both counted. One key for the dialog's whole life, so a retry is the
// same batch.
export function BillWorkDialog({
  workspaceId,
  from,
  through,
}: {
  workspaceId: string;
  /** the span offered: the month so far */
  from: string;
  through: string;
}) {
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const [pending, setPending] = useState(false);
  const [issue, setIssue] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const key = useRef("");
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;

  function start() {
    key.current = crypto.randomUUID();
    setResult(undefined);
    setIssue(false);
    setOpen(true);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const built = batchBody(String(data.get("from") ?? ""), String(data.get("until") ?? ""), issue);
    if (!built.ok) {
      setResult({ ok: false, message: "Check the span.", errors: built.errors });
      return;
    }
    setPending(true);
    const res = await billWork(workspaceId, built.body, key.current);
    setPending(false);
    if (!res.ok) {
      setResult(res);
      return;
    }
    setResult({ ok: true });
    setOpen(false);
    toast.add({
      title: batchSentence(res.batch),
      description: res.batch.failures.length > 0 ? res.batch.failures.join(" ") : undefined,
      type: res.batch.failures.length > 0 ? "error" : "success",
    });
  }

  return (
    <>
      <Button ref={opener} variant="outline" size="sm" onClick={start}>
        <ReceiptTextIcon aria-hidden data-icon="inline-start" />
        Bill completed work
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Bill completed work</DialogTitle>
              <DialogDescription>
                An invoice for each job done in these days and not yet invoiced, at the prices its lines were added at.
                A job is only ever billed once.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="Nothing was billed"
              message={failed && formMessage(failed, FIELDS)}
              requestId={failed?.requestId}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField id="bill-from" label="First day" error={errorFor(errors, "from")}>
                {(control) => (
                  <Input
                    {...control}
                    name="from"
                    type="date"
                    required
                    defaultValue={from}
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                  />
                )}
              </FormField>
              <FormField id="bill-until" label="Last day" error={errorFor(errors, "until")}>
                {(control) => <Input {...control} name="until" type="date" required defaultValue={through} />}
              </FormField>
            </div>
            <div className="flex items-center gap-2">
              <Checkbox id="bill-issue" checked={issue} onCheckedChange={(on) => setIssue(on)} />
              <Label htmlFor="bill-issue" className="font-normal">
                Issue each invoice as it&apos;s made, rather than leave it a draft
              </Label>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Bill work
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
