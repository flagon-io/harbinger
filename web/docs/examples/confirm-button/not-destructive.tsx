"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";

// Worth confirming, but nothing is destroyed: the confirm button is the plain main action.
export default function ConfirmButtonNotDestructive() {
  return (
    <ConfirmButton
      label="Sign out everywhere"
      title="Sign out of every other session?"
      description="Every browser and device but this one will need to sign in again."
      confirm="Sign out others"
      destructive={false}
      action={async () => undefined}
    />
  );
}
