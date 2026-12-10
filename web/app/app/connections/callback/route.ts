import { redirect } from "next/navigation";
import type { NextRequest } from "next/server";

import { CONNECT_EXPIRED, providerRefusal } from "@/lib/connections";
import { failConnection, finishConnection, spendBinding } from "@/lib/connections-flow";

// Where every connector's provider sends the browser back (the redirect URI each OAuth app registers): with a code and
// the state, or its refusal (error). The binding the browser kept is spent either way, and the outcome is said on the
// page the connection started from (lib/connections-flow.ts): the provider's refusal in our words, the API's in its.
export async function GET(request: NextRequest) {
  const query = request.nextUrl.searchParams;
  const started = await spendBinding();
  const error = query.get("error");
  if (error !== null) {
    redirect(await failConnection(started, providerRefusal(error)));
  }
  const code = query.get("code");
  const state = query.get("state");
  if (!code || !state) {
    redirect(await failConnection(started, CONNECT_EXPIRED));
  }
  redirect(await finishConnection(started, state, code));
}
