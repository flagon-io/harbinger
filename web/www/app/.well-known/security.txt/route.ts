import { connection } from "next/server";

import { securityTxt } from "@harbinger/config";

import { ownUrl } from "@/lib/site";

// Where to report a vulnerability (RFC 9116, securityTxt in @harbinger/config), with the site's own address and its
// security page: rendered per request from the install's settings, never at build time, since one image runs
// everywhere.
export async function GET() {
  await connection();
  const www = ownUrl();
  return new Response(securityTxt(`${www}/security`, www), {
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "public, max-age=3600" },
  });
}
