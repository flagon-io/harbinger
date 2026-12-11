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
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type Channel, type Purpose, type Sender, purposeLabel } from "@/lib/messaging";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { saveSender } from "./actions";

const FIELDS = ["channel", "name", "address", "reply_to", "is_default", "registration", "purposes"];
const PURPOSES: Purpose[] = ["informational", "marketing"];

// A sender, added or changed in its own dialog: an email address the workspace's email comes from (at one of its
// verified domains), or a number its texts do, in E.164; its name as recipients see it, what it may send, and whether
// it's its channel's default. A number's carrier registration is set here once the provider approves it. Its channel
// and address are fixed once it's added. Added with an Idempotency-Key, so a retry never adds two.
export function SenderDialog({
  workspaceId,
  sender,
  titleId,
}: {
  workspaceId: string;
  /** the sender being changed; none to add one */
  sender?: Sender;
  /** the row's title's id, which names the Edit button with it */
  titleId?: string;
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [channel, setChannel] = useState<Channel>(sender?.channel ?? "email");
  const [purposes, setPurposes] = useState<Purpose[]>(sender?.purposes ?? ["informational"]);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const id = sender ? `sender-${sender.id}` : "sender-new";

  function start() {
    setChannel(sender?.channel ?? "email");
    setPurposes(sender?.purposes ?? ["informational"]);
    setResult(undefined);
    setOpen(true);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await saveSender(workspaceId, sender, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({ title: sender ? "The sender is saved" : "The sender is added", type: "success" });
    }
  }

  return (
    <>
      {sender ? (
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
          <PlusIcon aria-hidden data-icon="inline-start" />
          Add sender
        </Button>
      )}
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{sender ? `Edit ${sender.address}` : "Add a sender"}</DialogTitle>
              <DialogDescription>
                {channel === "email"
                  ? "An address at one of the workspace's verified domains, that its email comes from."
                  : "A number from your text provider. Carriers deliver texts only from a number registered for what they're for."}
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title={sender ? "The sender wasn't saved" : "The sender wasn't added"}
              message={failed && formMessage(failed, FIELDS)}
              requestId={failed?.requestId}
            />
            {!sender && (
              <FormField id={`${id}-channel`} label="Sends" error={errorFor(errors, "channel")}>
                {(control) => (
                  <NativeSelect
                    {...control}
                    name="channel"
                    value={channel}
                    onChange={(e) => setChannel(e.target.value === "sms" ? "sms" : "email")}
                  >
                    <NativeSelectOption value="email">Email</NativeSelectOption>
                    <NativeSelectOption value="sms">Texts</NativeSelectOption>
                  </NativeSelect>
                )}
              </FormField>
            )}
            {!sender && (
              <FormField
                id={`${id}-address`}
                label={channel === "email" ? "Email address" : "Number"}
                description={channel === "sms" ? "With its country code, such as +14155550123." : undefined}
                error={errorFor(errors, "address")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="address"
                    type={channel === "email" ? "email" : "tel"}
                    required
                    maxLength={254}
                    autoComplete="off"
                  />
                )}
              </FormField>
            )}
            <FormField
              id={`${id}-name`}
              label="Name"
              description="As recipients see it: an email's From name, and a marketing text's signature."
              error={errorFor(errors, "name")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="name"
                  required
                  maxLength={100}
                  autoComplete="off"
                  defaultValue={sender?.name}
                />
              )}
            </FormField>
            {channel === "email" && (
              <FormField
                id={`${id}-reply-to`}
                label="Reply-to address"
                description="Optional: where replies go, if not to the address itself."
                error={errorFor(errors, "reply_to")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="reply_to"
                    type="email"
                    maxLength={254}
                    autoComplete="off"
                    defaultValue={sender?.reply_to ?? ""}
                  />
                )}
              </FormField>
            )}
            {sender?.channel === "sms" && (
              <FormField
                id={`${id}-registration`}
                label="Carrier registration"
                description="Set it to Approved once your provider says the number's registration is approved."
                error={errorFor(errors, "registration")}
              >
                {(control) => (
                  <NativeSelect {...control} name="registration" defaultValue={sender.registration}>
                    <NativeSelectOption value="pending">Pending</NativeSelectOption>
                    <NativeSelectOption value="approved">Approved</NativeSelectOption>
                    <NativeSelectOption value="rejected">Rejected</NativeSelectOption>
                  </NativeSelect>
                )}
              </FormField>
            )}
            <FieldSet className="gap-3" data-invalid={Boolean(errorFor(errors, "purposes"))}>
              <FieldLegend variant="label">May send</FieldLegend>
              {PURPOSES.map((p) => (
                <Field key={p} orientation="horizontal">
                  <Checkbox
                    id={`${id}-purpose-${p}`}
                    checked={purposes.includes(p)}
                    onCheckedChange={(on) =>
                      setPurposes(on ? [...purposes.filter((x) => x !== p), p] : purposes.filter((x) => x !== p))
                    }
                  />
                  <FieldContent>
                    <FieldLabel htmlFor={`${id}-purpose-${p}`}>{purposeLabel(p)}</FieldLabel>
                    <FieldDescription>
                      {p === "informational"
                        ? "About something the recipient has with the workspace: a visit, an order, a bill."
                        : "Anything that promotes: offers, news. Goes only to those who've agreed to it."}
                    </FieldDescription>
                  </FieldContent>
                </Field>
              ))}
              {purposes.map((p) => (
                <input key={p} type="hidden" name="purposes" value={p} />
              ))}
              <FieldError>{errorFor(errors, "purposes")}</FieldError>
            </FieldSet>
            {!sender?.is_default && (
              <Field orientation="horizontal">
                <Checkbox id={`${id}-default`} name="is_default" />
                <FieldContent>
                  <FieldLabel htmlFor={`${id}-default`}>Make it the default</FieldLabel>
                  <FieldDescription>
                    What a message that names no sender is sent from. A channel&apos;s first sender is its default.
                  </FieldDescription>
                </FieldContent>
              </Field>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {sender ? "Save" : "Add sender"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
