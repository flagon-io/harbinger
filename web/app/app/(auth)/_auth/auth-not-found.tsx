import Link from "next/link";
import { connection } from "next/server";

import { loadEnvironment, siteUrls } from "@harbinger/config";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { currentUser } from "@/lib/api";
import { knownSignedIn } from "@/lib/result";

import { AuthFrame, tapHeight } from "./auth-frame";

// A 404 in the account pages' look: the lockup, the words, and the way on in the card. Signed out (or with the API
// unable to say), signing in or making a workspace; signed in, back to their workspace. Either way, the way to the
// site under it. It says nothing of what exists, to anyone.
export async function AuthNotFound() {
  await connection();
  const { www } = siteUrls(loadEnvironment(process.env));
  const signedIn = await knownSignedIn(currentUser);
  return (
    <AuthFrame
      title="This page isn't here"
      subtitle={
        signedIn
          ? "The link may be old, or the address mistyped. Your workspaces are right where you left them."
          : "The link may be old, or the address mistyped. Sign in to find your way back to your workspace."
      }
      footer={
        <p className="text-center text-sm text-muted-foreground">
          <a href={www} className="underline-offset-4 hover:text-foreground hover:underline">
            Go to the Harbinger site
          </a>
        </p>
      }
    >
      <div className="flex flex-col gap-2">
        {signedIn ? (
          <>
            <Link href="/" className={buttonVariants({ className: tapHeight })}>
              Go to your workspace
            </Link>
            <Link href="/settings/workspaces" className={buttonVariants({ variant: "outline", className: tapHeight })}>
              Your workspaces
            </Link>
          </>
        ) : (
          <>
            <Link href="/login" className={buttonVariants({ className: tapHeight })}>
              Sign in
            </Link>
            <Link href="/signup" className={buttonVariants({ variant: "outline", className: tapHeight })}>
              Create a workspace
            </Link>
          </>
        )}
      </div>
    </AuthFrame>
  );
}
