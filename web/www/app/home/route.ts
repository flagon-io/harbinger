import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { currentUser, myWorkspaces } from "@/lib/api";
import { ApiUnavailableError } from "@/lib/result";
import { SESSION_COOKIE, endedSessionCookie, landing } from "@/lib/session";

// Home (/) for someone with a session, which the proxy rewrites here (HOME_PATH): a redirect, decided before anything
// is drawn, so the site's frame never shows on the way to a workspace. Search engines never carry a session, so they
// always get the home page itself.
//
// - Signed in: to their first workspace, or to making one.
// - A session the API refused (401): the cookie is cleared, and they're sent home again, now signed out. No loop: the
//   proxy hands / here only while there's a cookie.
// - The API down: to sign-in, which keeps the cookie and says what's wrong, as SESSION_REFUSED_PATH does. Never
//   shown as being signed out.
export async function GET() {
  const jar = await cookies();
  if (!jar.has(SESSION_COOKIE)) {
    redirect("/");
  }
  let to: string;
  try {
    const user = await currentUser();
    if (!user) {
      jar.set(SESSION_COOKIE, "", endedSessionCookie());
      to = "/";
    } else {
      to = landing(await myWorkspaces());
    }
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
    to = "/login";
  }
  redirect(to);
}
