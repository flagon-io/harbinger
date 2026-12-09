import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { api, type User } from "@/lib/api";
import { SESSION_COOKIE, endedSessionCookie } from "@/lib/session";

// Where a page sends someone whose session the API refused (lib/session.ts, SESSION_REFUSED_PATH): a page can't clear
// a cookie as it renders, so it comes here. The refusal is checked again, never taken on a link's word, so nobody can
// be signed out by a link to it: only a session the API says is over (401) is cleared. Then sign-in, every time: with
// the API down the cookie is kept, and the sign-in form says what's wrong; still signed in, sign-in sends them home.
export async function GET() {
  const jar = await cookies();
  if (jar.has(SESSION_COOKIE)) {
    const res = await api<User>("GET", "/users/me");
    if (res.status === 401) {
      jar.set(SESSION_COOKIE, "", endedSessionCookie());
    }
  }
  redirect("/login");
}
