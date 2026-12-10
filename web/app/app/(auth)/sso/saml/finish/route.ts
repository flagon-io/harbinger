import type { NextRequest } from "next/server";

import { siteUrl } from "@harbinger/config";

import { postedFromApp, readFormBody, readSAMLPost, samlRefusal } from "@/lib/sso";
import { failSignIn, finishSignIn, spendBinding } from "@/lib/sso-finish";

// Where a SAML provider's response is finished: posted on by the app's own page at the workspace's ACS URL
// (/sso/saml/<workspace ID>), same-origin, so the sign-in's binding cookie, and the session a test needs, come with it.
// A post from anywhere else is refused before anything is read or spent. lib/sso-finish.ts finishes it, as it does
// OpenID Connect's (POST /sso-callbacks, with the response for the code, RelayState for the state), and the browser
// goes on by a 303, so what it loads next is a GET.
export async function POST(request: NextRequest) {
  if (!postedFromApp(request.headers, siteUrl(process.env, "app"))) {
    return new Response("This page takes posts from Harbinger alone.\n", {
      status: 403,
      headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
    });
  }
  const started = await spendBinding();
  const body = await readFormBody(request);
  const post = body === null ? ({ ok: false, reason: "malformed" } as const) : readSAMLPost(body);
  const to = post.ok
    ? await finishSignIn(started, post.relayState, { saml_response: post.samlResponse })
    : await failSignIn(started, samlRefusal(post.reason));
  return new Response(null, { status: 303, headers: { Location: to, "Cache-Control": "no-store" } });
}
