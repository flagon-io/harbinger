"use client";

import { PencilIcon, PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { createPasskey, passkeyError, passkeysSupported } from "@harbinger/config/webauthn";
import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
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

import { errorFor, formMessage } from "@/lib/forms";
import { defaultPasskeyName, PASSKEY_NAME_MAX_LENGTH } from "@/lib/passkeys";

import type { ActionResult } from "../_settings/action-result";
import { FailedAlert } from "../_settings/failed-alert";
import { useStepUp } from "../_settings/step-up";
import { addPasskey, removePasskey, renamePasskey, startPasskey } from "./actions";

// Adding a passkey: its own dialog, asking what to call it (the device it's made on, to start with), then the
// browser's own prompt makes it. It confirms it's you first when the API asks, before the browser asks for the key, so
// the key is made once. A browser that can't make one says so here, and the button does nothing else. disabled when
// there are as many keys as anyone may have.
export function AddPasskey({ disabled = false, label = "Add a passkey" }: { disabled?: boolean; label?: string }) {
  const withStepUp = useStepUp();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const [name, setName] = useState("");
  const form = useRef<HTMLFormElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setResult(await add(name.trim()));
    setPending(false);
  }

  async function add(named: string): Promise<ActionResult> {
    if (!passkeysSupported()) {
      return { ok: false, message: "This browser can't use passkeys. Try another browser or device." };
    }
    const started = await withStepUp(() => startPasskey());
    if (!started.ok) {
      return started;
    }
    let credential: Record<string, unknown>;
    try {
      credential = await createPasskey(started.registration.options);
    } catch (error) {
      return { ok: false, message: passkeyError(error) };
    }
    const res = await addPasskey(started.registration.id, named, credential);
    if (res.ok) {
      setOpen(false);
      toast.add({
        title: "Your passkey is added",
        description: `${named} signs you in where a passkey is asked for.`,
        type: "success",
      });
    }
    return res;
  }

  return (
    <>
      <Button
        size="sm"
        ref={opener}
        disabled={disabled}
        onClick={() => {
          setResult(undefined);
          setName(defaultPasskeyName(navigator.userAgent));
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        {label}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Add a passkey</DialogTitle>
              <DialogDescription>
                Your browser will ask you to use your fingerprint, face, device PIN or a security key. Its private part
                never leaves your device.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The passkey wasn't added"
              message={failed && formMessage(failed, ["name"])}
              requestId={failed?.requestId}
            />
            <FormField
              id="passkey-name"
              label="Name"
              description="To tell it apart from your others: the device or key it's on."
              error={errorFor(failed?.errors, "name")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="name"
                  required
                  maxLength={PASSKEY_NAME_MAX_LENGTH}
                  autoComplete="off"
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Continue
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

// Renaming a key, from its row (named by the row's title, titleId): its own dialog, with the name it has.
export function RenamePasskey({ id, name, titleId }: { id: string; name: string; titleId: string }) {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    setPending(true);
    const res = await renamePasskey(id, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      setOpen(false);
      toast.add({ title: "Your passkey is renamed", type: "success" });
    }
  }

  return (
    <>
      <Button
        variant="outline"
        size="sm"
        ref={opener}
        id={`rename-${id}`}
        aria-labelledby={`rename-${id} ${titleId}`}
        onClick={() => {
          setResult(undefined);
          setOpen(true);
        }}
      >
        <PencilIcon aria-hidden data-icon="inline-start" />
        Rename
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Rename passkey</DialogTitle>
              <DialogDescription>What you call it changes nothing about how it signs you in.</DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The passkey wasn't renamed"
              message={failed && formMessage(failed, ["name"])}
              requestId={failed?.requestId}
            />
            <FormField id={`passkey-name-${id}`} label="Name" error={errorFor(failed?.errors, "name")}>
              {(control) => (
                <Input
                  {...control}
                  name="name"
                  required
                  maxLength={PASSKEY_NAME_MAX_LENGTH}
                  autoComplete="off"
                  defaultValue={name}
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
                Save
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

// Removing a key, after asking, from its row: it confirms it's you first when the API asks, over the question. Once
// it's gone, focus moves to the section, since the button that had it went with the row.
export function RemovePasskey({ id, titleId }: { id: string; titleId: string }) {
  const withStepUp = useStepUp();
  return (
    <ConfirmButton
      label="Remove"
      id={`remove-${id}`}
      ariaLabelledBy={`remove-${id} ${titleId}`}
      title="Remove this passkey?"
      description="It won't sign you in again. Your device may keep it until you delete it there too."
      confirm="Remove passkey"
      action={async () => {
        const res = await withStepUp(() => removePasskey(id));
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: "Your passkey is removed", type: "success" });
        document.getElementById("passkeys")?.focus();
      }}
    />
  );
}
