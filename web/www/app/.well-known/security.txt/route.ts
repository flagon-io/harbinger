import { connection } from "next/server";

import { securityContact, securityTxt } from "@harbinger/config";

import { ownUrl } from "@/lib/site";

// Where to report a vulnerability (RFC 9116, securityTxt in @harbinger/config): the install's contact
// (SECURITY_CONTACT), or the site's own security page, which is its policy too, with the site's own address. Rendered
// per request from the install's settings, never at build time, since one image runs everywhere.
export async function GET() {
  await connection();
  const www = ownUrl();
  const policy = `${www}/security`;
  return new Response(securityTxt(securityContact(process.env, policy) ?? policy, policy, www), {
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "public, max-age=3600" },
  });
}
