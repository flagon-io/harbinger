import { cookies } from "next/headers";

import { SESSION_COOKIE } from "@/lib/session";

/**
 * Whether a page of yours is drawn in your account's frame, or the account pages' (the (account) layout): with a
 * session's cookie, the frame. The layout and a page that draws itself either way (an invitation) ask the same.
 */
export async function inAccountShell(): Promise<boolean> {
  return (await cookies()).has(SESSION_COOKIE);
}
