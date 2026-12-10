import type { NextRequest } from "next/server";

import { nonceHeader } from "@harbinger/config";
import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { readFormBody, readSAMLPost, relayedFields, samlRelayPage } from "@/lib/sso";

// A workspace's ACS URL (its SAML entity ID too): where its identity provider posts its response (HTTP-POST binding,
// SAMLResponse and RelayState). That post is cross-site, so the browser sends it without the app's cookies (SameSite
// Lax): neither the sign-in's binding nor the session. So nothing is finished here: the browser is answered with a
// page of the app's own that posts the same two fields on to /sso/saml/finish at once (lib/sso.ts, samlRelayPage),
// same-origin, where the cookies come along. Fields the app can't read are posted on empty (relayedFields), for the
// next step to say what went wrong where it started. Never cached, and its script runs by this response's nonce.
export async function POST(request: NextRequest, ctx: RouteContext<"/sso/saml/[workspace]">) {
  const { workspace } = await ctx.params;
  if (!isTypeId(idPrefixes.workspace, workspace)) {
    return new Response("This page isn't here.\n", {
      status: 404,
      headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
    });
  }
  const body = await readFormBody(request);
  const fields = relayedFields(body === null ? null : readSAMLPost(body));
  return new Response(samlRelayPage(fields, request.headers.get(nonceHeader) ?? ""), {
    headers: { "Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store" },
  });
}
