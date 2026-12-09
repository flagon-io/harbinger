import { connection } from "next/server";

import { policyUrl, securityContact, securityTxt } from "@harbinger/config";

import { urls } from "@/lib/site";

// Where to report a vulnerability (RFC 9116, securityTxt in @harbinger/config): the install's contact
// (SECURITY_CONTACT), or its security policy, with that policy. An install with neither has nowhere to send a report,
// so there's no file. Rendered per request from the environment the server runs in, never at build time, since one
// image runs everywhere.
export async function GET() {
  await connection();
  const policy = policyUrl(process.env, "security");
  const contact = securityContact(process.env, policy);
  if (!contact) {
    return new Response("Not found\n", { status: 404, headers: { "Content-Type": "text/plain; charset=utf-8" } });
  }
  return new Response(securityTxt(contact, policy, urls().docs), {
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "public, max-age=3600" },
  });
}
