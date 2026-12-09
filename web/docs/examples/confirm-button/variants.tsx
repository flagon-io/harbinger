"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";

const ok = async () => undefined;

// The trigger takes any of Button's variants and sizes: outline and small by default, to sit in a row.
export default function ConfirmButtonVariants() {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <ConfirmButton
        label="Revoke"
        title="Revoke it?"
        description="This can't be undone."
        confirm="Revoke"
        action={ok}
      />
      <ConfirmButton
        label="Delete workspace"
        variant="destructive"
        size="default"
        title="Delete Acme Supply?"
        description="Every record in it is deleted. This can't be undone."
        confirm="Delete workspace"
        action={ok}
      />
    </div>
  );
}
