"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";

// When the action fails, the dialog stays open with what went wrong and the request ID support asks for.
export default function ConfirmButtonFailure() {
  return (
    <ConfirmButton
      label="Remove"
      ariaLabel="Remove Sam Rivera"
      title="Remove Sam Rivera from Acme Supply?"
      description="They lose access to the workspace at once. You can invite them again later."
      confirm="Remove member"
      action={async () => {
        await new Promise((done) => setTimeout(done, 800));
        return {
          message: "The workspace couldn't be reached. Try again.",
          requestId: "0193a5c2-7f1e-7c4b-9d2a-1b3c4d5e6f70",
        };
      }}
    />
  );
}
