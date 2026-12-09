import { connection } from "next/server";

import { policyUrl, securityTxt } from "@harbinger/config";

import { urls } from "@/lib/site";

// Where to report a vulnerability (RFC 9116, securityTxt in @harbinger/config), with the install's own policy:
// rendered per request from the environment the server runs in, never at build time, since one image runs everywhere.
export async function GET() {
  await connection();
  return new Response(securityTxt(policyUrl(process.env, "security"), urls().docs), {
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "public, max-age=3600" },
  });
}
