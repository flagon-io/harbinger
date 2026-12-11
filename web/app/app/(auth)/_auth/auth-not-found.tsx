import Link from "next/link";
import { connection } from "next/server";

import { siteUrl } from "@harbinger/config";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { currentUser } from "@/lib/api";
import { knownSignedIn } from "@/lib/result";
import { singleWorkspace, WORKSPACES_PAGE } from "@/lib/workspace-mode";

import { AuthFrame } from "./auth-frame";

// A 404 in the account pages' look: the lockup, the words, and the way on in the card. Signed out (or with the API
// unable to say), signing in or making a workspace; signed in, back to their workspace. Either way, the way to the
// site under it, or with no site (SITE_PUBLIC_URL=none), to the app's own home. It says nothing of what exists, to
// anyone. Where the install runs a single workspace, nothing about more than one: no list of your workspaces, and
// signing up rather than making a workspace, which only its first person does.
export async function AuthNotFound() {
  await connection();
  const www = siteUrl(process.env, "www");
  const single = singleWorkspace();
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
          {www ? (
            <a href={www} className="underline-offset-4 hover:text-foreground hover:underline">
              Go to the Harbinger site
            </a>
          ) : (
            <Link href="/" prefetch={false} className="underline-offset-4 hover:text-foreground hover:underline">
              Go to the home page
            </Link>
          )}
        </p>
      }
    >
      <div className="flex flex-col gap-2">
        {signedIn ? (
          <>
            <Link href="/" prefetch={false} className={buttonVariants({ className: tapHeight })}>
              Go to your workspace
            </Link>
            {!single && (
              <Link href={WORKSPACES_PAGE} className={buttonVariants({ variant: "outline", className: tapHeight })}>
                Your workspaces
              </Link>
            )}
          </>
        ) : (
          <>
            <Link href="/login" className={buttonVariants({ className: tapHeight })}>
              Sign in
            </Link>
            <Link href="/signup" className={buttonVariants({ variant: "outline", className: tapHeight })}>
              {single ? "Sign up" : "Create a workspace"}
            </Link>
          </>
        )}
      </div>
    </AuthFrame>
  );
}
