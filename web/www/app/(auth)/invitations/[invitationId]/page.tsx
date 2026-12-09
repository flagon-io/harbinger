import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import { api, currentUser, type MyInvitation, requestTime, toSignIn } from "@/lib/api";
import { isInvitationId } from "@/lib/invitations";
import { signedOut } from "@/lib/result";
import { roleLabel } from "@/lib/workspaces";

import { AuthFrame } from "../../_auth/auth-frame";
import { Answer, SignInAs } from "./answer";

export const metadata: Metadata = { title: "Invitation", robots: { index: false } };

// An invitation, from the link in its email: who invited you, to which workspace, as what and until when, to accept
// or decline. The link carries no secret, so it shows nothing to someone signed out but the way to sign in or sign
// up, coming back here after. Signed in as someone it isn't for, the API answers 404, as for one that's gone: the page
// names the account you're in and offers to switch, and says nothing of the invitation. Who's asking is read per
// request, behind a skeleton of the page, as sign-in's is.
export default function InvitationPage({ params }: PageProps<"/invitations/[invitationId]">) {
  return (
    <Suspense fallback={<InvitationSkeleton />}>
      <Invitation params={params} />
    </Suspense>
  );
}

function InvitationSkeleton() {
  return (
    <div aria-busy className="flex flex-1 flex-col items-center px-4 pt-16 pb-8 sm:px-6">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <div className="flex flex-col items-center gap-6">
          <Skeleton className="size-10 rounded-full" />
          <Skeleton className="h-8 w-56" />
        </div>
        <Skeleton className="h-48 w-full rounded-xl" />
      </div>
    </div>
  );
}

async function Invitation({ params }: { params: Promise<{ invitationId: string }> }) {
  const { invitationId } = await params;
  if (!isInvitationId(invitationId)) {
    notFound();
  }
  const user = await currentUser();
  if (!user) {
    return (
      <AuthFrame
        title="You've been invited"
        subtitle="Sign in with the address the invitation was sent to, or sign up with it, to see it."
      >
        <SignInAs invitationId={invitationId} />
      </AuthFrame>
    );
  }
  const [res, now] = await Promise.all([api<MyInvitation>("GET", `/invitations/${invitationId}`), requestTime()]);
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return (
      <AuthFrame
        title={res.status === 404 ? "This invitation isn't here" : "This invitation can't be shown just now"}
        subtitle={
          res.status === 404 ? (
            <>
              You&apos;re signed in as <span className="font-medium text-foreground">{user.email}</span>. It may be for
              another of your accounts, or it was revoked, declined or accepted.
            </>
          ) : (
            "Harbinger didn't answer as it should. Try again in a moment."
          )
        }
      >
        <SignInAs invitationId={invitationId} switching />
      </AuthFrame>
    );
  }
  const inv = res.data;
  const expired = new Date(inv.expires_at).getTime() <= now;
  const inviter = inv.invited_by_name ?? inv.invited_by_email ?? "Someone";
  return (
    <AuthFrame
      title={`Join ${inv.workspace_name}`}
      subtitle={`${inviter} invited you, as ${inv.role === "member" ? "a" : "an"} ${roleLabel(inv.role).toLowerCase()}.`}
    >
      <div className="flex flex-col gap-6">
        <div className="flex items-center gap-3">
          <WorkspaceMark name={inv.workspace_name} />
          <div className="grid min-w-0 text-sm">
            <span className="truncate font-medium">{inv.workspace_name}</span>
            <span className="truncate text-muted-foreground">
              {inv.invited_by_email ? `From ${inv.invited_by_email}` : `/${inv.workspace_slug}`}
            </span>
          </div>
        </div>
        <p className="text-sm text-muted-foreground">
          {expired ? "It expired " : "It works until "}
          <LocalTime value={inv.expires_at} />
          {expired ? ". Ask whoever invited you to send it again." : "."}
        </p>
        {!expired && <Answer invitationId={inv.id} />}
      </div>
    </AuthFrame>
  );
}
