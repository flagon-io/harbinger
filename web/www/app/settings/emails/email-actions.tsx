"use client";

import { useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { Email } from "@/lib/api";

import { useStepUp } from "../_settings/step-up";
import { makePrimary, removeEmail } from "./actions";
import { VerifyDialog } from "./verify-dialog";

// What can be done with one address, from its row (named by the row's title, titleId): verifying one that waits for
// its code; making a verified one primary, and removing one that isn't. Making one primary and removing one confirm
// it's you first when the API asks, over the question.

export function VerifyEmail({ email, titleId }: { email: Email; titleId: string }) {
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  return (
    <>
      <Button
        ref={opener}
        size="sm"
        id={`verify-${email.id}`}
        aria-labelledby={`verify-${email.id} ${titleId}`}
        onClick={() => setOpen(true)}
      >
        Verify
      </Button>
      {open && <VerifyDialog email={email} open={open} onOpenChange={setOpen} finalFocus={opener} />}
    </>
  );
}

export function MakePrimary({ email, titleId }: { email: Email; titleId: string }) {
  const withStepUp = useStepUp();
  return (
    <ConfirmButton
      label="Make primary"
      variant="outline"
      size="sm"
      id={`primary-${email.id}`}
      ariaLabelledBy={`primary-${email.id} ${titleId}`}
      title={`Make ${email.email} your primary address?`}
      description="Your account's mail, sign-in codes and security notices included, goes there from now on. Every personal access token of yours is revoked, so scripts using one stop working until you give them a new one."
      confirm="Make primary"
      action={async () => {
        const res = await withStepUp(() => makePrimary(email.id));
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `${email.email} is your primary address`, type: "success" });
        document.getElementById("emails")?.focus();
      }}
    />
  );
}

export function RemoveEmail({ email, titleId }: { email: Email; titleId: string }) {
  const withStepUp = useStepUp();
  return (
    <ConfirmButton
      label="Remove"
      variant="ghost"
      size="sm"
      id={`remove-${email.id}`}
      ariaLabelledBy={`remove-${email.id} ${titleId}`}
      title={`Remove ${email.email}?`}
      description="It no longer signs you in. You can add it again later, with a new code."
      confirm="Remove address"
      destructive
      action={async () => {
        const res = await withStepUp(() => removeEmail(email.id));
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `${email.email} is removed`, type: "success" });
        document.getElementById("emails")?.focus();
      }}
    />
  );
}
