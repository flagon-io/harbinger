"use client";

import { CheckIcon, ImageIcon, NotebookPenIcon, PlayIcon, SkipForwardIcon } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useRef, useState } from "react";

import { newTypeId } from "@harbinger/config/typeid";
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
import { Field, FieldError } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import {
  type VisitEventBody,
  type VisitEventKind,
  type VisitStatus,
  recordedAt,
  visitEventBody,
  visitOpen,
} from "@/lib/agreements";
import { errorFor, formMessage } from "@/lib/forms";

import { SignaturePad } from "@/app/_signature/signature-pad";
import type { WriteResult } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";
import { recordVisitEvent } from "./actions";

/** Where the device is, when it's allowed to say and says within a few seconds; nothing otherwise. */
function locate(): Promise<GeolocationPosition | null> {
  return new Promise((resolve) => {
    if (typeof navigator === "undefined" || !navigator.geolocation) {
      resolve(null);
      return;
    }
    navigator.geolocation.getCurrentPosition(resolve, () => resolve(null), {
      enableHighAccuracy: true,
      timeout: 8000,
      maximumAge: 60_000,
    });
  });
}

type Inputs = { note?: string; signedBy?: string; signature?: string };

/**
 * Records events at one visit as the phone app will: each made here, once, with its own ID (a visitevent_ TypeID),
 * the device's time and, when it's allowed, its place, and an Idempotency-Key; sending the same thing again (a retry
 * after a lost answer, a double tap) sends that same event, so it's recorded once. Changing what's sent makes a new
 * one.
 */
function useRecorder(workspaceId: string, visitId: string) {
  const op = useRef<{ fingerprint: string; body: VisitEventBody; key: string } | null>(null);
  return async function record(kind: VisitEventKind, inputs: Inputs): Promise<WriteResult> {
    const fingerprint = JSON.stringify([kind, inputs]);
    if (!op.current || op.current.fingerprint !== fingerprint) {
      const at = new Date();
      const built = visitEventBody({
        id: newTypeId("visitevent"),
        kind,
        recorded: recordedAt(at, await locate()),
        ...inputs,
      });
      if (!built.ok) {
        return { ok: false, message: built.message, errors: { [built.field]: built.message } };
      }
      op.current = { fingerprint, body: built.body, key: crypto.randomUUID() };
    }
    const res = await recordVisitEvent(workspaceId, visitId, op.current.body, op.current.key);
    if (res.ok) {
      op.current = null;
    }
    return res;
  };
}

// What a technician does at a stop, phone-first: big buttons, one tap to start, and a dialog each to complete it (notes,
// the customer's signature and name), skip it (why) or add a note. A visit not yet started is started or skipped; one
// under way is completed or skipped; either takes a note, as does one that's done. Photos wait for a files service.
//
// Recording an application at a stop (a product, its amount and rate, the area and target, the weather) belongs here,
// once application records land: a "Record an application" dialog posting to /application-records with the visit's
// ID, built the same way as these events (docs/engineering/open-work.md).
export function StopActions({
  workspaceId,
  visitId,
  status,
  customer,
}: {
  workspaceId: string;
  visitId: string;
  status: VisitStatus;
  customer: string;
}) {
  const record = useRecorder(workspaceId, visitId);
  const [starting, setStarting] = useState(false);
  const open = visitOpen(status);

  async function start() {
    setStarting(true);
    const res = await record("started", {});
    setStarting(false);
    toast.add(
      res.ok
        ? { title: `Started at ${customer}`, type: "success" }
        : { title: "It wasn't started", description: res.message, type: "error" },
    );
  }

  return (
    <div className="flex flex-wrap gap-2">
      {status === "scheduled" && (
        <Button size="lg" onClick={start} disabled={starting} className="flex-1 sm:flex-none">
          {starting ? <Spinner aria-hidden /> : <PlayIcon aria-hidden data-icon="inline-start" />}
          Start
        </Button>
      )}
      {status === "in_progress" && (
        <EventDialog
          kind="completed"
          record={record}
          customer={customer}
          trigger={
            <>
              <CheckIcon aria-hidden data-icon="inline-start" />
              Complete
            </>
          }
          primary
        />
      )}
      {open && (
        <EventDialog
          kind="skipped"
          record={record}
          customer={customer}
          trigger={
            <>
              <SkipForwardIcon aria-hidden data-icon="inline-start" />
              Skip
            </>
          }
        />
      )}
      <EventDialog
        kind="note"
        record={record}
        customer={customer}
        trigger={
          <>
            <NotebookPenIcon aria-hidden data-icon="inline-start" />
            Add note
          </>
        }
      />
    </div>
  );
}

const DIALOG: Record<
  Exclude<VisitEventKind, "started">,
  { title: (c: string) => string; description: string; note: string; submit: string; done: string; required: boolean }
> = {
  completed: {
    title: (c) => `Complete the visit at ${c}`,
    description: "What was done, and the customer's signature if they're there to sign.",
    note: "What was done",
    submit: "Complete visit",
    done: "The visit is completed",
    required: false,
  },
  skipped: {
    title: (c) => `Skip the visit at ${c}`,
    description: "It's marked skipped, with why, for whoever plans the next one.",
    note: "Why it's skipped",
    submit: "Skip visit",
    done: "The visit is skipped",
    required: true,
  },
  note: {
    title: (c) => `Add a note at ${c}`,
    description: "Kept with the visit, with when and where you wrote it.",
    note: "Note",
    submit: "Add note",
    done: "The note is added",
    required: true,
  },
};

function EventDialog({
  kind,
  record,
  customer,
  trigger,
  primary = false,
}: {
  kind: Exclude<VisitEventKind, "started">;
  record: (kind: VisitEventKind, inputs: Inputs) => Promise<WriteResult>;
  customer: string;
  trigger: ReactNode;
  primary?: boolean;
}) {
  const words = DIALOG[kind];
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const [signature, setSignature] = useState("");
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const id = `stop-${kind}-${useId().replace(/:/g, "")}`;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const inputs: Inputs = { note: String(data.get("note") ?? "") };
    if (kind === "completed") {
      inputs.signedBy = String(data.get("signed_by") ?? "");
      inputs.signature = signature;
    }
    setPending(true);
    const res = await record(kind, inputs);
    setPending(false);
    setResult(res);
    if (res.ok) {
      setOpen(false);
      setSignature("");
      toast.add({ title: words.done, type: "success" });
    }
  }

  return (
    <>
      <Button
        ref={opener}
        size="lg"
        variant={primary ? "default" : "outline"}
        className="flex-1 sm:flex-none"
        onClick={() => {
          setResult(undefined);
          setSignature("");
          setOpen(true);
        }}
      >
        {trigger}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{words.title(customer)}</DialogTitle>
              <DialogDescription>{words.description}</DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="Nothing was recorded"
              message={failed && formMessage(failed, ["note", "signed_by", "signature", "kind", "recorded"])}
              requestId={failed?.requestId}
            />
            <FormField
              id={`${id}-note`}
              label={words.note}
              description={words.required ? undefined : "Optional."}
              error={errorFor(failed?.errors, "note")}
            >
              {(control) => (
                <Textarea
                  {...control}
                  name="note"
                  required={words.required}
                  maxLength={5000}
                  rows={3}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            {kind === "completed" && (
              <>
                <Field data-invalid={Boolean(errorFor(failed?.errors, "signature"))}>
                  <span id={`${id}-signature-label`} className="text-sm font-medium">
                    Customer&apos;s signature
                  </span>
                  <SignaturePad id={`${id}-signature`} labelledBy={`${id}-signature-label`} onChange={setSignature} />
                  <FieldError>{errorFor(failed?.errors, "signature")}</FieldError>
                </Field>
                <FormField
                  id={`${id}-signed-by`}
                  label="Signed by"
                  description={signature ? "The signer's name, as they give it." : "Optional: the signer's name."}
                  error={errorFor(failed?.errors, "signed_by")}
                >
                  {(control) => <Input {...control} name="signed_by" maxLength={200} autoComplete="off" />}
                </FormField>
                <p className="flex items-center gap-2 text-sm text-muted-foreground">
                  <ImageIcon aria-hidden className="size-4" />
                  Photos: coming soon.
                </p>
              </>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Back
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {words.submit}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
