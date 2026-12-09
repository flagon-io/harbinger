import { redirect } from "next/navigation";
import { connection } from "next/server";
import { Suspense } from "react";

import { loadEnvironment } from "@harbinger/config";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { currentUser, myWorkspaces } from "@/lib/api";
import { knownSignedIn } from "@/lib/result";
import { RETURN_TO, safeReturnTo } from "@/lib/return-to";
import { seededAccountsFor } from "@/lib/seeded-accounts";
import { landing } from "@/lib/session";

import { authWidths, type AuthWidth } from "./auth-frame";
import { LoginForm } from "./login-form";
import { SignupForm } from "./signup-form";

// /login and /signup: whole pages of their own, without the site's header and footer, for someone signed out; anyone
// signed in goes home, to their workspace. With the API down, the form shows all the same (knownSignedIn): submitting
// it says what's wrong, where an error page would leave nothing to try. Signing up asks for more, so its column is
// wider (AuthFrame).
//
// A page that sent someone here to sign in names itself in ?return_to= (lib/return-to.ts): signing in, or up, goes
// back there instead of home, and so does arriving already signed in. Only a path on www is ever followed.
export function AuthPage({
  mode,
  searchParams,
}: {
  mode: "login" | "signup";
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  return (
    <Suspense fallback={<AuthSkeleton width={mode === "signup" ? "wide" : "narrow"} />}>
      <SignedOutOnly mode={mode} searchParams={searchParams} />
    </Suspense>
  );
}

// The page's shape while it's checked who's asking: the mark, the title and the form's box, where they'll be.
function AuthSkeleton({ width }: { width: AuthWidth }) {
  return (
    <div className="flex flex-1 flex-col items-center px-4 pt-16 pb-8 sm:px-6">
      <div className={`flex w-full flex-col gap-6 ${authWidths[width].column}`}>
        <div className="flex flex-col items-center gap-6">
          <Skeleton className="size-10 rounded-full" />
          <Skeleton className="h-8 w-56" />
        </div>
        <Skeleton className="h-96 w-full rounded-xl" />
      </div>
    </div>
  );
}

// The seeded accounts sign-in offers are decided per request, from the environment the server runs in, never at
// build: one image runs in every environment, and production's never offers them.
async function SignedOutOnly({
  mode,
  searchParams,
}: {
  mode: "login" | "signup";
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const returnTo = safeReturnTo((await searchParams)[RETURN_TO]) ?? undefined;
  if (await knownSignedIn(currentUser)) {
    // Straight to where they land: a redirect to / would leave / in the address bar over their workspace.
    // Should the list fail, home decides instead.
    redirect(returnTo ?? (await myWorkspaces().then(landing, () => "/")));
  }
  if (mode === "signup") {
    return <SignupForm returnTo={returnTo} />;
  }
  await connection();
  return <LoginForm seeded={seededAccountsFor(loadEnvironment(process.env))} returnTo={returnTo} />;
}
