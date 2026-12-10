import { cookies } from "next/headers";

import { api, type Result } from "./api";
import { navigable } from "./authorize";
import {
  BINDING_COOKIE,
  CONNECT_EXPIRED,
  type Connection,
  type ConnectionRequest,
  NOTICE_COOKIE,
  type Notice,
  type Owner,
  type Started,
  bindingCookie,
  bindingValue,
  noticeCookie,
  noticeValue,
  readBinding,
  readNotice,
  safeReturn,
  workspaceOfState,
} from "./connections";

// Connecting another system, both ends: starting it (POST .../connection-requests), which answers the provider's
// consent page and a binding kept in a cookie only the callback reads; and finishing it at /connections/callback
// (POST .../connection-callbacks with the state, the code and the binding), whose outcome is kept for the page it goes
// back to. Server-side only. Not kept free of Next.js, unlike lib/connections.ts.

/** What starts a connection: the connector, whose it is to be, where to come back to, and, to reconnect, the connection. */
export type ConnectStart = {
  workspaceId: string;
  connector: string;
  owner?: Owner;
  returnTo: string;
  connectionId?: string;
};

/** Starts connecting, keeps the binding, and answers where to send the browser: the provider's consent page. */
export async function startConnection(start: ConnectStart): Promise<Result<string>> {
  const returnTo = safeReturn(start.returnTo);
  const body: Record<string, string> = { connector: start.connector, return_to: returnTo };
  if (start.owner) {
    body.owner = start.owner;
  }
  if (start.connectionId) {
    body.connection_id = start.connectionId;
  }
  const res = await api<ConnectionRequest>(
    "POST",
    `/workspaces/${encodeURIComponent(start.workspaceId)}/connection-requests`,
    body,
  );
  if (!res.ok) {
    return res;
  }
  if (!navigable(res.data.authorize_url)) {
    return { ok: false, status: 502, error: { message: "Something went wrong on our side. Try again in a moment." } };
  }
  (await cookies()).set(BINDING_COOKIE, bindingValue({ binding: res.data.binding, returnTo }), bindingCookie());
  return { ok: true, status: res.status, data: res.data.authorize_url };
}

/** The connection this browser started, from its binding's cookie, cleared: a binding finishes once. */
export async function spendBinding(): Promise<Started | null> {
  const jar = await cookies();
  const started = readBinding(jar.get(BINDING_COOKIE)?.value);
  jar.set(BINDING_COOKIE, "", bindingCookie(0));
  return started;
}

/** Keeps what happened for the page it goes back to. */
export async function keepNotice(n: Notice): Promise<void> {
  (await cookies()).set(NOTICE_COOKIE, noticeValue(n), noticeCookie());
}

/** The notice kept for the page, if any. */
export async function connectionNotice(): Promise<Notice | null> {
  return readNotice((await cookies()).get(NOTICE_COOKIE)?.value);
}

/** Keeps why connecting failed, and answers the page it started from, to say so there. */
export async function failConnection(started: Started | null, message: string): Promise<string> {
  await keepNotice({ ok: false, message });
  return safeReturn(started?.returnTo);
}

/** Finishes connecting with what the provider sent back, and answers where the browser goes next. */
export async function finishConnection(started: Started | null, state: string, code: string): Promise<string> {
  const workspace = workspaceOfState(state);
  if (!started || !workspace) {
    return failConnection(started, CONNECT_EXPIRED);
  }
  const res = await api<Connection & { return_to: string; renewed: boolean }>(
    "POST",
    `/workspaces/${encodeURIComponent(workspace)}/connection-callbacks`,
    { state, code, binding: started.binding },
  );
  if (!res.ok) {
    return failConnection(started, res.error.message);
  }
  const { connector_name: name, account_email: email, renewed } = res.data;
  await keepNotice({
    ok: true,
    message: renewed ? `${name} (${email}) is connected again.` : `${name} is connected as ${email}.`,
  });
  return safeReturn(res.data.return_to, started.returnTo);
}
