import type { Metadata } from "next";
import { headers } from "next/headers";

import { signOut } from "@/app/actions";
import { currentUser, myWorkspaces, toSignIn } from "@/lib/api";

import { AuthFrame, AuthSwitch } from "../_auth/auth-frame";
import { NewWorkspaceForm } from "./new-workspace-form";

export const metadata: Metadata = { title: "New workspace" };

// Making a workspace, in the account pages' frame rather than the site's: making your first is the step after signing
// up, so it looks like that step, with nothing to wander off to. Someone with workspaces already has the way back to
// them under the card; everyone has who they're signed in as, and the way out, as the consent page does. Who's asking
// is read per request, behind loading.tsx, the page's own shape.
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
      width="wide"
      title={first ? "Make your first workspace" : "New workspace"}
      subtitle={
        first
          ? "Everything in Harbinger happens in a workspace: a business's people, data and settings. Make yours, or ask to be invited to one."
          : "A workspace is where a business works: its people, its data, its settings. You can belong to several."
      }
      footer={
        <>
          {!first && (
            <AuthSwitch prompt="Not now?" href="/settings/workspaces">
              Back to your workspaces
            </AuthSwitch>
          )}
          <SignedInAs email={user.email} />
        </>
      }
    >
      <NewWorkspaceForm host={host} />
    </AuthFrame>
  );
}

// Who's making it, and the way out for someone in the wrong account: a form, so it works before the page's script.
function SignedInAs({ email }: { email: string }) {
  return (
    <form action={signOut.bind(null, undefined)} className="text-center text-sm text-muted-foreground">
      Signed in as <span className="font-medium text-foreground">{email}</span>.{" "}
      <button
        type="submit"
        className="relative font-medium text-primary underline-offset-4 after:absolute after:-inset-x-2 after:-inset-y-3.5 hover:underline"
      >
        Sign out
      </button>
    </form>
  );
}
