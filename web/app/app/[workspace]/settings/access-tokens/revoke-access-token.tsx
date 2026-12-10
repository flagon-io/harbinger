"use client";

import { useRouter } from "next/navigation";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { revokeAccessToken } from "./actions";

// Revoking one of the workspace's tokens, from its row or its own page (then back to the list, at `back`). Once it's
// gone from the list, focus moves to the list's heading, since the button that had it went with the row.
export function RevokeAccessToken({
  workspaceId,
  id,
  name,
  back,
}: {
  workspaceId: string;
  id: string;
  name: string;
  back?: string;
}) {
  const router = useRouter();
  return (
    <ConfirmButton
      label="Revoke"
      ariaLabel={back ? undefined : `Revoke ${name}`}
      title={`Revoke “${name}”?`}
      description="Anything using this token stops working at once. This can't be undone; you can generate a new token instead."
      confirm="Revoke token"
      action={async () => {
        const res = await revokeAccessToken(workspaceId, id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `“${name}” revoked`, type: "success" });
        if (back) {
          router.push(back);
        } else {
          document.getElementById("access-tokens")?.focus();
        }
      }}
    />
  );
}
