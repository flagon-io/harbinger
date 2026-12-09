"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { useStepUp } from "../_settings/step-up";
import { removePassword } from "./actions";

// Removing your password, after asking: from then on you sign in by a code emailed to you. It confirms it's you
// first when the API asks, over the question; then focus goes to the section, whose form is now "Set a password".
export function RemovePassword() {
  const withStepUp = useStepUp();
  return (
    <ConfirmButton
      label="Remove password"
      variant="outline"
      size="sm"
      title="Remove your password?"
      description="You'll sign in with a code we email you instead. Your sessions and tokens stay as they are, and you can set a password again at any time."
      confirm="Remove password"
      destructive
      action={async () => {
        const res = await withStepUp(() => removePassword());
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: "Your password is removed", type: "success" });
        document.getElementById("password")?.focus();
      }}
    />
  );
}
