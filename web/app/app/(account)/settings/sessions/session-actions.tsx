"use client";

import { LogOutIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useTransition } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { signOut } from "@/app/actions";
import { forgetRecentsHere } from "@/lib/recents";

import { revokeSession, signOutOtherSessions } from "../actions";

const revoked = "That browser is signed out at once. Signing in there again starts a new session.";

// Revoking a session, from its row (named by the row's title, titleId) or its own page (then back to the list). Once
// it's gone, focus moves to the list's heading, since the button that had it went with the row.
export function RevokeSession({ id, titleId, back = false }: { id: string; titleId: string; back?: boolean }) {
  const router = useRouter();
  return (
    <ConfirmButton
      label="Revoke"
      id={`revoke-${id}`}
      ariaLabelledBy={`revoke-${id} ${titleId}`}
      title="Revoke this session?"
      description={revoked}
      confirm="Revoke session"
      action={async () => {
        const res = await revokeSession(id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: "Session revoked", type: "success" });
        if (back) {
          router.push("/settings/sessions");
        } else {
          document.getElementById("sessions")?.focus();
        }
      }}
    />
  );
}

// Ending every other session at once: for a lost device, or someone else signed in as you.
export function SignOutOthers() {
  return (
    <ConfirmButton
      label="Sign out everywhere else"
      title="Sign out everywhere else?"
      description="Every other browser signed in to your account is signed out at once. You stay signed in here."
      confirm="Sign out everywhere else"
      action={async () => {
        const res = await signOutOtherSessions();
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: "Signed out everywhere else", type: "success" });
        document.getElementById("sessions")?.focus();
      }}
    />
  );
}

// This browser's session can't be revoked from here, only ended: signing out.
export function SignOutHere() {
  const [pending, start] = useTransition();
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={pending}
      onClick={() => {
        forgetRecentsHere();
        start(() => signOut());
      }}
    >
      <LogOutIcon aria-hidden data-icon="inline-start" />
      Sign out
    </Button>
  );
}
