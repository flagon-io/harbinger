import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { Suspense } from "react";

import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { StepUpProvider } from "@/app/(account)/settings/_settings/step-up";
import { accountOf } from "@/lib/account";
import { api, currentUser, myWorkspaces, scopeCatalog, toSignIn } from "@/lib/api";
import { authorizeParams, authorizePath, navigable } from "@/lib/authorize";
import { type AuthorizationRequest, approval, consentFor, offeredWorkspaces, reachedWorkspaces } from "@/lib/consent";
import { ApiUnavailableError, signedOut } from "@/lib/result";
import { fieldErrors } from "@/lib/session";

import { authWidths } from "../../_auth/auth-frame";
import { AuthorizeProblem } from "./authorize-problem";
import { Consent } from "./consent";

export const metadata: Metadata = { title: "Authorize an app", robots: { index: false, follow: false } };

// The authorization endpoint (docs/engineering/apps.md#the-flow): an app sends the browser here to ask for access to
// the person's account. A whole page of its own, like sign-in's, centered, with nothing to wander off to.
//
// 1. Parameters that can't be read (no client, no redirect URI, one sent twice) are said here, and nothing is sent.
// 2. Signed out, they sign in, or up, and come back to this exact address (lib/return-to.ts).
// 3. The API checks the request (POST /authorization-requests). An unknown client, or a redirect URI that isn't the
//    client's, is 422: an error on this page, and the browser is never sent to a redirect URI that didn't check out.
//    A client whose document its host won't give us right now is 503: said here as that, to try again, not unknown.
//    Once both check out, a refusal is for the client to hear: the browser goes back to it, with the error.
// 4. Otherwise consent: who's asking, what for, and which workspaces. A verified, registered client whose grant
//    already covers the request alone goes straight back, approved.
export default function Authorize({ searchParams }: PageProps<"/oauth/authorize">) {
  return (
    <Suspense fallback={<ConsentSkeleton />}>
      <AuthorizeRequest searchParams={searchParams} />
    </Suspense>
  );
}

async function AuthorizeRequest({ searchParams }: { searchParams: PageProps<"/oauth/authorize">["searchParams"] }) {
  const search = await searchParams;
  const parsed = authorizeParams(search);
  if (!parsed.ok) {
    return <AuthorizeProblem title="This link isn't a valid request" problem={parsed.problem} />;
  }
  const here = authorizePath(search);
  const user = await currentUser();
  if (!user) {
    return toSignIn(here);
  }
  const res = await api<AuthorizationRequest>("POST", "/authorization-requests", parsed.params);
  if (signedOut(res)) {
    return toSignIn(here);
  }
  if (res.status === 422 && !res.ok) {
    return <AuthorizeProblem title="We can't connect this app" problem={unverifiedProblem(res.error)} />;
  }
  if (res.status === 503 && !res.ok) {
    // The app is known by a document on its own site, which its site won't give us right now: it isn't unknown.
    return (
      <AuthorizeProblem
        title="We can't reach this app right now"
        problem="Harbinger couldn't get the app's details from its site, so nothing has been shared with it. Try connecting again in a few minutes."
      />
    );
  }
  if (!res.ok) {
    throw new ApiUnavailableError("/authorization-requests", res.status, res.requestId);
  }
  const request = res.data;
  if (!request.id || !request.client) {
    // Refused after the client and its redirect URI checked out: the client hears why, at its redirect URI.
    if (request.redirect_to && navigable(request.redirect_to)) {
      redirect(request.redirect_to);
    }
    throw new ApiUnavailableError("/authorization-requests", res.status);
  }
  const [workspaces, catalog] = await Promise.all([myWorkspaces(), scopeCatalog()]);
  const consent = consentFor(request, catalog.ok ? catalog.data : []);
  if (consent.skip) {
    const chosen = approval({ all: false, picked: [] }, request.grant);
    if (chosen.ok) {
      const decided = await api<{ redirect_to: string }>(
        "POST",
        `/authorization-requests/${request.id}/decisions`,
        chosen.body,
      );
      if (decided.ok && navigable(decided.data.redirect_to)) {
        redirect(decided.data.redirect_to);
      }
    }
    // Couldn't go straight back: ask, as for any other client.
  }
  const mine = workspaces.map(({ id, name }) => ({ id, name }));
  return (
    <StepUpProvider account={accountOf(user)}>
      <Consent
        request={{ id: request.id, client: request.client, grant: request.grant }}
        consent={consent}
        offered={offeredWorkspaces(mine, request.grant)}
        reached={reachedWorkspaces(mine, request.grant)}
        email={user.email}
        returnTo={here}
      />
    </StepUpProvider>
  );
}

// A request whose client or redirect URI didn't check out, said for the person: who to blame, and that nothing went
// anywhere.
function unverifiedProblem(error: { message: string; errors?: Record<string, string[]> }): string {
  const errors = fieldErrors(error);
  if (errors.client_id) {
    return "Harbinger doesn't recognize the app that sent you here, so nothing has been shared with it. Go back to the app and try connecting again.";
  }
  if (errors.redirect_uri) {
    return "The app asked to send you back to an address it hasn't registered, so we won't send you there. Nothing has been shared with it.";
  }
  const details = Object.values(errors);
  return details.length > 0 ? `${error.message} ${details.join(" ")}` : error.message;
}

// The page's shape while the request is checked: the mark, the title and the card, where they'll be.
function ConsentSkeleton() {
  return (
    <div className="flex flex-1 flex-col items-center px-4 pt-16 pb-8 sm:px-6">
      <div className={`flex w-full flex-col gap-6 ${authWidths.wide.column}`}>
        <div className="flex flex-col items-center gap-6">
          <Skeleton className="size-12 rounded-xl" />
          <Skeleton className="h-8 w-64" />
        </div>
        <Skeleton className="h-112 w-full rounded-xl" />
      </div>
    </div>
  );
}
