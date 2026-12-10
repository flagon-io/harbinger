import { NextResponse, type NextRequest } from "next/server";

import { endedSessionCookie, SIGN_IN_PATH, sessionCookieName } from "@/lib/session";

// Where a page sends an operator whose session the API refused (401), or who has none: the cookie is cleared here,
// where a response can do it, and they go on to sign in. Never a loop: the sign-in needs no session.
export async function GET(request: NextRequest) {
  const res = NextResponse.redirect(new URL(SIGN_IN_PATH, request.nextUrl), 303);
  const name = sessionCookieName(process.env);
  res.cookies.delete({ name, ...endedSessionCookie(name) });
  res.headers.set("Cache-Control", "no-store");
  return res;
}
