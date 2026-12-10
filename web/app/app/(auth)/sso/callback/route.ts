import { redirect } from "next/navigation";
import type { NextRequest } from "next/server";

import { SSO_EXPIRED, providerRefusal } from "@/lib/sso";
import { failSignIn, finishSignIn, spendBinding } from "@/lib/sso-finish";

// Where an OpenID Connect provider sends the browser back (the redirect URI every workspace registers): with a code
// and the state, or its refusal (error). lib/sso-finish.ts finishes it, spending the binding either way: the
// provider's refusal is said in our words, the API's in its own, which say the step.
export async function GET(request: NextRequest) {
  const query = request.nextUrl.searchParams;
  const started = await spendBinding();
  const error = query.get("error");
  if (error !== null) {
    redirect(await failSignIn(started, providerRefusal(error)));
  }
  const code = query.get("code");
  const state = query.get("state");
  if (!code || !state) {
    redirect(await failSignIn(started, SSO_EXPIRED));
  }
  redirect(await finishSignIn(started, state, { code }));
}
