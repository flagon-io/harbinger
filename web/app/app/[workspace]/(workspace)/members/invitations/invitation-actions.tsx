"use client";

import { useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { Invitation } from "@/lib/api";

import { resend, revoke } from "./actions";

// What can be done with one invitation, from its row (named by the row's title, titleId): sending it again, with 7
// more days to answer, and revoking it, which stops its link working.
export function InvitationActions({
  workspaceId,
  invitation,
  titleId,
}: {
  workspaceId: string;
  invitation: Invitation;
  titleId: string;
}) {
  const [sending, setSending] = useState(false);
  const who = invitation.email ?? invitation.invitee_name ?? "them";
  return (
    <>
      <Button
        variant="outline"
        size="sm"
        id={`resend-${invitation.id}`}
        aria-labelledby={`resend-${invitation.id} ${titleId}`}
        disabled={sending}
        onClick={async () => {
          setSending(true);
          const res = await resend(workspaceId, invitation.id, crypto.randomUUID());
          setSending(false);
          toast.add(
            res.ok
              ? { title: `Sent to ${who} again`, type: "success" }
              : { title: "It wasn't sent", description: res.message, type: "error" },
          );
        }}
      >
        {sending && <Spinner aria-hidden />}
        Resend
      </Button>
      <ConfirmButton
        label="Revoke"
        variant="ghost"
        id={`revoke-${invitation.id}`}
        ariaLabelledBy={`revoke-${invitation.id} ${titleId}`}
        title={`Revoke the invitation to ${who}?`}
        description="Its link stops working. You can invite them again later."
        confirm="Revoke invitation"
        action={async () => {
          const res = await revoke(workspaceId, invitation.id);
          return res.ok ? undefined : res;
        }}
        onConfirmed={() => {
          toast.add({ title: `The invitation to ${who} is revoked`, type: "success" });
          document.getElementById("invitations")?.focus();
        }}
      />
    </>
  );
}
