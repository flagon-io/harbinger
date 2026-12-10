import { redirect } from "next/navigation";
import { connection } from "next/server";
import { Suspense } from "react";

import { loadEnvironment, policyUrl, siteUrl } from "@harbinger/config";

import { currentUser, myWorkspaces, type Workspace } from "@/lib/api";
import { knownSignedIn } from "@/lib/result";
import { RETURN_TO, safeReturnTo } from "@/lib/return-to";
import { seededAccountsFor } from "@/lib/seeded-accounts";
import { landing } from "@/lib/session";
import { singleWorkspace } from "@/lib/workspace-mode";

import { LoginForm } from "./login-form";
import { SignupForm } from "./signup-form";

type SearchParams = Promise<Record<string, string | string[] | undefined>>;

// /login and /signup: whole pages of their own, without the site's header and footer, for someone signed out; anyone
// signed in goes where they land (landing): their workspace, or choosing one. With the API down, the form shows all
// the same (knownSignedIn): submitting it says what's wrong, where an error page would leave nothing to try.
//
// A page that sent someone here to sign in names itself in ?return_to= (lib/return-to.ts): signing in, or up, goes
// back there instead of home, and so does arriving already signed in. Only a path on www is ever followed.
//
// The form is drawn at once, never a skeleton of it: it needs nothing from the API. Until the request is read (where
// to return to, and the seeded accounts, which sit in the email field at its own height) it's the same form without
// them. Who's asking is checked beside it, never around it, so nobody waits on the API to see the form.
export function AuthPage({ mode, searchParams }: { mode: "login" | "signup"; searchParams: SearchParams }) {
  return (
    <>
      <Suspense fallback={mode === "signup" ? <SignupForm /> : <LoginForm seeded={[]} />}>
        <AuthForm mode={mode} searchParams={searchParams} />
      </Suspense>
      <Suspense fallback={null}>
        <SignedOutOnly searchParams={searchParams} />
      </Suspense>
    </>
  );
}

// The seeded accounts sign-in offers are decided per request, from the environment the server runs in, never at
// build: one image runs in every environment, and production's never offers them.
async function AuthForm({ mode, searchParams }: { mode: "login" | "signup"; searchParams: SearchParams }) {
  const returnTo = safeReturnTo((await searchParams)[RETURN_TO]) ?? undefined;
  await connection();
  const environment = loadEnvironment(process.env);
  // The wordmark goes to the site, or with none, the app's own /.
  const home = siteUrl(process.env, "www") ?? undefined;
  if (mode === "signup") {
    const policies = { terms: policyUrl(process.env, "terms"), privacy: policyUrl(process.env, "privacy") };
    return <SignupForm returnTo={returnTo} home={home} policies={policies} />;
  }
  return <LoginForm seeded={seededAccountsFor(environment)} returnTo={returnTo} home={home} />;
}

async function SignedOutOnly({ searchParams }: { searchParams: SearchParams }) {
  if (await knownSignedIn(currentUser)) {
    // Straight to where they land: a redirect to / would leave / in the address bar over their workspace.
    // Should the list fail, home decides instead.
    const returnTo = safeReturnTo((await searchParams)[RETURN_TO]) ?? undefined;
    const lands = (workspaces: Workspace[]) => landing(workspaces, singleWorkspace());
    redirect(returnTo ?? (await myWorkspaces().then(lands, () => "/")));
  }
  return null;
}
