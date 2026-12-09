import type { Metadata } from "next";
import { headers } from "next/headers";

import { AuthFrame } from "@/app/(auth)/_auth/auth-frame";
import { currentUser, myWorkspaces, toSignIn } from "@/lib/api";

import { NewWorkspaceForm } from "./new-workspace-form";

export const metadata: Metadata = { title: "New workspace" };

// Making a workspace, the first or another, as a page of yours, in your account's frame: your settings and your
// workspaces are in the sidebar beside it, and signing out is in your account menu. Making your first is the step after
// signing up, so the form leads the page, welcoming, as that step's own card. Who's asking is read per request, behind
// loading.tsx, the page's own shape.
export default async function NewWorkspace() {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  const first = (await myWorkspaces()).length === 0;
  // The host this page was reached on, so the address reads as the URL it'll be: localhost:3002/,
  // app.useharbinger.dev/, app.useharbinger.com/. Only shown, never trusted.
  const host = (await headers()).get("host") ?? "app.useharbinger.com";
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
    >
      <NewWorkspaceForm host={host} />
    </AuthFrame>
  );
}
