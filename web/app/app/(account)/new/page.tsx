import type { Metadata } from "next";
import { headers } from "next/headers";

import { siteUrl } from "@harbinger/config";

import { AuthFrame, AuthSwitch } from "@/app/(auth)/_auth/auth-frame";
import { currentUser, type MyInvitation, myInvitations, myWorkspaces, toSignIn } from "@/lib/api";

import { NewWorkspaceForm } from "./new-workspace-form";

export const metadata: Metadata = { title: "New workspace" };

// Making a workspace, the first or another, as a page of yours, in your account's frame: your settings and your
// workspaces are in the sidebar beside it, and signing out is in your account menu. Making your first is the step after
// signing up, so the form leads the page, welcoming, as that step's own card. Under it, when someone has invited you,
// the way to that invitation: what someone removed from their only workspace, or invited before they had one, most
// likely wants. Who's asking is read per request, behind loading.tsx, the page's own shape.
export default async function NewWorkspace() {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  const [workspaces, invitations] = await Promise.all([myWorkspaces(), myInvitations()]);
  const first = workspaces.length === 0;
  // The host this page was reached on, so the address reads as the URL it'll be, or else the install's app
  // (APP_PUBLIC_URL). Only shown, never trusted.
  const host = (await headers()).get("host") ?? new URL(siteUrl(process.env, "app")).host;
  return (
    <AuthFrame
      inShell
      width="wide"
      title={first ? "Make your first workspace" : "New workspace"}
      subtitle={
        first
          ? "Everything in Harbinger happens in a workspace: a business's people, data and settings. Make yours, or ask to be invited to one."
          : "A workspace is where a business works: its people, its data, its settings. You can belong to several."
      }
      footer={invitations.length > 0 && <Invited invitations={invitations} />}
    >
      <NewWorkspaceForm host={host} />
    </AuthFrame>
  );
}

// The invitations waiting for you, in one line under the card: the one, to answer on its own page, or how many, on
// your workspaces' page.
function Invited({ invitations }: { invitations: MyInvitation[] }) {
  if (invitations.length === 1) {
    const [inv] = invitations;
    return (
      <AuthSwitch prompt={`${inv.workspace_name} invited you.`} href={`/invitations/${inv.id}`}>
        See the invitation
      </AuthSwitch>
    );
  }
  return (
    <AuthSwitch prompt={`You have ${invitations.length} invitations.`} href="/settings/workspaces#invitations">
      See them
    </AuthSwitch>
  );
}
