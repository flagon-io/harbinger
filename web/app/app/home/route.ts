import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { currentUser, myWorkspaces } from "@/lib/api";
import { ApiUnavailableError } from "@/lib/result";
import { SESSION_COOKIE, endedSessionCookie, landing } from "@/lib/session";
import { singleWorkspace } from "@/lib/workspace-mode";

// The app's home (/), which the proxy rewrites here (HOME_PATH): a redirect, decided before anything is drawn, so /
// is never a page of its own.
//
// - Signed out: to sign in.
// - Signed in: to where they land (landing): making a workspace, their only one, or choosing among several.
// - A session the API refused (401): the cookie is cleared, and they're sent to sign in.
// - The API down: to sign-in, which keeps the cookie and says what's wrong, as SESSION_REFUSED_PATH does. Never
//   shown as being signed out.
export async function GET() {
  const jar = await cookies();
  if (!jar.has(SESSION_COOKIE)) {
    redirect("/login");
  }
  let to: string;
  try {
    const user = await currentUser();
    if (!user) {
      jar.set(SESSION_COOKIE, "", endedSessionCookie());
      to = "/login";
    } else {
      to = landing(await myWorkspaces(), singleWorkspace());
    }
  } catch (err) {
    if (!(err instanceof ApiUnavailableError)) {
      throw err;
    }
    to = "/login";
  }
  redirect(to);
}
