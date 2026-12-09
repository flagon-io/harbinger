import { connection } from "next/server";

import { loadEnvironment, siteUrls } from "@harbinger/config";

import { securityTxt } from "@/lib/security-txt";

// Where to report a vulnerability (RFC 9116), with this environment's addresses: rendered per request from the
// environment the server runs in, never at build time, since one image runs everywhere.
export async function GET() {
  await connection();
  const www = siteUrls(loadEnvironment(process.env)).www;
  return new Response(securityTxt(www), {
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "public, max-age=3600" },
  });
}
