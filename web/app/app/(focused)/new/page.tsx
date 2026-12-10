import type { Metadata } from "next";
import { headers } from "next/headers";
import { redirect } from "next/navigation";

import { AuthSwitch } from "@/app/(auth)/_auth/auth-frame";
import {
  currentUser,
  type JoinableWorkspace,
  joinableWorkspaces,
  type MyInvitation,
  myInvitations,
  myWorkspaces,
  planChoices,
  toSignIn,
} from "@/lib/api";
import { chosenPlan } from "@/lib/plans";
import { singleWorkspace } from "@/lib/workspace-mode";

import { NewWorkspaceColumn } from "./new-workspace-column";
import { NewWorkspaceForm } from "./new-workspace-form";

export const metadata: Metadata = { title: "New workspace" };

// Making a workspace, the first or another: one page, one task, outside every sidebar (the focused frame,
// ../layout.tsx). A short heading, then the form: the name, the address under it, the plan where the install bills its
// workspaces (where it doesn't, there's no plan to choose, and nothing is said of one), and one button. Making your
// first is the step after signing up, so it welcomes you. Under it, when someone has invited you, the way to that
// invitation: what someone removed from their only workspace, or invited before they had one, most likely wants; with
// none, when a workspace is open to people at your verified address's domain, the way to join it.
// Who's asking is read per request, behind loading.tsx, the page's own shape. Where the install runs a single workspace,
// only its first person makes it: anyone in it already is taken to it, and anyone else who tries is told by the API.
export default async function NewWorkspace({ searchParams }: PageProps<"/new">) {
  const user = await currentUser();
  if (!user) {
    return toSignIn("/new");
  }
  const [workspaces, invitations, joinable, choices, asked] = await Promise.all([
    myWorkspaces(),
    myInvitations(),
    joinableWorkspaces(),
    planChoices(),
    searchParams.then((p) => p.plan),
  ]);
  const single = singleWorkspace();
  if (single && workspaces.length > 0) {
    redirect(`/${workspaces[0].slug}`);
  }
  // The host this page was reached on, so the address reads as the URL it'll be: localhost:3002/,
  // app.useharbinger.dev/, app.useharbinger.com/. Only shown, never trusted.
  const host = (await headers()).get("host") ?? "app.useharbinger.com";
  return (
    <NewWorkspaceColumn
      first={workspaces.length === 0}
      footer={
        invitations.length > 0 ? (
          <Invited invitations={invitations} single={single} />
        ) : (
          !single && joinable.length > 0 && <Joinable workspaces={joinable} />
        )
      }
    >
      <NewWorkspaceForm host={host} choices={choices} chosen={chosenPlan(choices, asked)} />
    </NewWorkspaceColumn>
  );
}

// The workspaces you may join at your verified address's domain, in one line under the card: the way to them, on your
// workspaces' page, where each is joined.
function Joinable({ workspaces }: { workspaces: JoinableWorkspace[] }) {
  const prompt =
    workspaces.length === 1
      ? `${workspaces[0].name} is open to people at ${workspaces[0].unicode}.`
      : `${workspaces.length} workspaces are open to people at your domain.`;
  return (
    <AuthSwitch prompt={prompt} href="/settings/workspaces#joinable">
      {workspaces.length === 1 ? "Join it" : "See them"}
    </AuthSwitch>
  );
}

// The invitations waiting for you, in one line under the card: the one, to answer on its own page, or how many, on
// your workspaces' page. Where the install runs a single workspace (single), every one is to it: the first.
function Invited({ invitations, single }: { invitations: MyInvitation[]; single: boolean }) {
  if (invitations.length === 1 || single) {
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
