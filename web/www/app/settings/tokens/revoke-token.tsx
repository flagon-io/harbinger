"use client";

import { useRouter } from "next/navigation";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { revokeToken } from "../actions";

// Revoking a token, from its row or its own page (then back to the list). Once it's gone, focus moves to the list's
// heading, since the button that had it went with the row.
export function RevokeToken({ id, name, back = false }: { id: string; name: string; back?: boolean }) {
  const router = useRouter();
  return (
    <ConfirmButton
      label="Revoke"
      ariaLabel={back ? undefined : `Revoke ${name}`}
      title={`Revoke “${name}”?`}
      description="Anything using this token stops working at once. This can't be undone; you can generate a new token instead."
      confirm="Revoke token"
      action={async () => {
        const res = await revokeToken(id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `“${name}” revoked`, type: "success" });
        if (back) {
          router.push("/settings/tokens");
        } else {
          document.getElementById("tokens")?.focus();
        }
      }}
    />
  );
}
