import type { Metadata } from "next";
import { headers } from "next/headers";

import { AuthSwitch } from "@/app/(auth)/_auth/auth-frame";
import { currentUser, type MyInvitation, myInvitations, myWorkspaces, planChoices, toSignIn } from "@/lib/api";
import { chosenPlan } from "@/lib/plans";

import { NewWorkspaceColumn } from "./new-workspace-column";
import { NewWorkspaceForm } from "./new-workspace-form";

export const metadata: Metadata = { title: "New workspace" };

// Making a workspace, the first or another: one page, one task, outside every sidebar (the focused frame,
// ../layout.tsx). A short heading, then the form: the name, the address under it, the plan where the install bills its
// workspaces (where it doesn't, there's no plan to choose, and nothing is said of one), and one button. Making your
// first is the step after signing up, so it welcomes you. Under it, when someone has invited you, the way to that
// invitation: what someone removed from their only workspace, or invited before they had one, most likely wants.
// Who's asking is read per request, behind loading.tsx, the page's own shape.
export default async function NewWorkspace({ searchParams }: PageProps<"/new">) {
  const user = await currentUser();
  if (!user) {
    return toSignIn("/new");
  }
  const [workspaces, invitations, choices, asked] = await Promise.all([
    myWorkspaces(),
    myInvitations(),
    planChoices(),
    searchParams.then((p) => p.plan),
  ]);
  // The host this page was reached on, so the address reads as the URL it'll be: localhost:3002/,
  // app.useharbinger.dev/, app.useharbinger.com/. Only shown, never trusted.
  const host = (await headers()).get("host") ?? "app.useharbinger.com";
  return (
    <NewWorkspaceColumn
      first={workspaces.length === 0}
      footer={invitations.length > 0 && <Invited invitations={invitations} />}
    >
      <NewWorkspaceForm host={host} choices={choices} chosen={chosenPlan(choices, asked)} />
    </NewWorkspaceColumn>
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
