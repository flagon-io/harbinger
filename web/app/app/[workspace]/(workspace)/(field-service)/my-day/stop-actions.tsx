"use client";

import { BanIcon, CarFrontIcon, CheckIcon, ImageIcon, MapPinCheckIcon, NotebookPenIcon } from "lucide-react";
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
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import {
  ON_SITE_REASONS,
  type VisitEventBody,
  type VisitEventKind,
  recordedAt,
  stopActions,
  visitEventBody,
} from "@/lib/visits";

import { recordVisitEvent } from "./actions";
import { SignaturePad } from "./signature-pad";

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

type Inputs = { reason?: string; note?: string; signedBy?: string; signature?: string };

type Recorder = (kind: VisitEventKind, inputs: Inputs) => Promise<ActionResult>;

/**
 * Records events at one visit as the phone app will: each made here, once, with its own ID (a visitevent_ TypeID),
 * the device's time and, when it's allowed, its place, and an Idempotency-Key; sending the same thing again (a retry
 * after a lost answer, a double tap) sends that same event, so it's recorded once. Changing what's sent makes a new
 * one.
 */
function useRecorder(workspaceId: string, visitId: string): Recorder {
  const op = useRef<{ fingerprint: string; body: VisitEventBody; key: string } | null>(null);
  return async function record(kind, inputs) {
    const fingerprint = JSON.stringify([kind, inputs]);
    if (!op.current || op.current.fingerprint !== fingerprint) {
      const built = visitEventBody({
        id: newTypeId("visitevent"),
        kind,
        recorded: recordedAt(new Date(), await locate()),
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

/** What a one-tap button records, and what it says. */
const TAP: Record<"en_route" | "arrived", { label: string; icon: ReactNode; done: (c: string) => string }> = {
  en_route: {
    label: "On my way",
    icon: <CarFrontIcon aria-hidden data-icon="inline-start" />,
    done: (c) => `On your way to ${c}`,
  },
  arrived: {
    label: "Arrived",
    icon: <MapPinCheckIcon aria-hidden data-icon="inline-start" />,
    done: (c) => `Arrived at ${c}`,
  },
};

// What a technician does at a stop, phone-first: big buttons, one tap each for on my way and arrived, and a dialog each
// to complete it (notes, the customer's signature and name), say it couldn't be done (why, and a note) or add a note.
// What's offered follows where the visit stands (stopActions): on my way until it's begun, arrived until they're there,
// complete or not completed until it's ended; a note always. Photos wait for a files service.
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
  status: string;
  customer: string;
}) {
  const record = useRecorder(workspaceId, visitId);
  const [tapping, setTapping] = useState<"en_route" | "arrived" | null>(null);
  const actions = stopActions(status);
  // The next step stands out: arriving once they're on the way, completing once they're there.
  const next = actions.includes("en_route") ? "en_route" : actions.includes("arrived") ? "arrived" : "completed";

  async function tap(kind: "en_route" | "arrived") {
    setTapping(kind);
    const res = await record(kind, {});
    setTapping(null);
    toast.add(
      res.ok
        ? { title: TAP[kind].done(customer), type: "success" }
        : { title: "Nothing was recorded", description: res.message, type: "error" },
    );
  }

  return (
    <div className="flex flex-wrap gap-2">
      {(["en_route", "arrived"] as const)
        .filter((kind) => actions.includes(kind))
        .map((kind) => (
          <Button
            key={kind}
            size="lg"
            variant={next === kind ? "default" : "outline"}
            onClick={() => tap(kind)}
            disabled={tapping !== null}
            className="flex-1 sm:flex-none"
          >
            {tapping === kind ? <Spinner aria-hidden /> : TAP[kind].icon}
            {TAP[kind].label}
          </Button>
        ))}
      {actions.includes("completed") && (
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
          primary={next === "completed"}
        />
      )}
      {actions.includes("not_completed") && (
        <EventDialog
          kind="not_completed"
          record={record}
          customer={customer}
          trigger={
            <>
              <BanIcon aria-hidden data-icon="inline-start" />
              Couldn&apos;t do it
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

type DialogKind = "completed" | "not_completed" | "note";

const DIALOG: Record<
  DialogKind,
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
  not_completed: {
    title: (c) => `The visit at ${c} couldn't be done`,
    description: "Say why, for whoever books the next visit.",
    note: "Anything else",
    submit: "Record it",
    done: "The visit is recorded as not completed",
    required: false,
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
  kind: DialogKind;
  record: Recorder;
  customer: string;
  trigger: ReactNode;
  primary?: boolean;
}) {
  const words = DIALOG[kind];
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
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
    if (kind === "not_completed") {
      inputs.reason = String(data.get("reason") ?? "");
    }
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
              message={failed && formMessage(failed, ["reason", "note", "signed_by", "signature", "kind", "recorded"])}
              requestId={failed?.requestId}
            />
            {kind === "not_completed" && (
              <FormField id={`${id}-reason`} label="Why" error={errorFor(failed?.errors, "reason")}>
                {(control) => (
                  <NativeSelect
                    {...control}
                    name="reason"
                    required
                    defaultValue=""
                    className="w-full"
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                  >
                    <NativeSelectOption value="" disabled>
                      Choose why
                    </NativeSelectOption>
                    {ON_SITE_REASONS.map((r) => (
                      <NativeSelectOption key={r.value} value={r.value}>
                        {r.label}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                )}
              </FormField>
            )}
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
                  autoFocus={kind !== "not_completed"}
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
