"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

export default function ConfirmButtonDemo() {
  return (
    <ConfirmButton
      label="Revoke"
      ariaLabel="Revoke Deploy script"
      title="Revoke “Deploy script”?"
      description="Anything using this token stops working at once. This can't be undone; you can generate a new token instead."
      confirm="Revoke token"
      action={async () => {
        await new Promise((done) => setTimeout(done, 800));
        return undefined;
      }}
      onConfirmed={() => toast.add({ title: "“Deploy script” revoked", type: "success" })}
    />
  );
}
