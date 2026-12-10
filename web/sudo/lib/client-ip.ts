// Who the console calls the API for, by address: the API checks the gate by it (SUDO_GATE=networks) and limits
// sign-ins by it, and every call the console makes reaches it from the console's own address. As the app does
// (web/app/lib/client-ip.ts). Kept free of Next.js so node --test runs it as it is.

import { clientAddress, clientIpHeader, internalTokenHeader, type ClientSource } from "@harbinger/config/origin";

/**
 * The headers every call to the API carries: the internal token, which lets the call past the API's origin lock, and
 * with it the operator's address, as the proxy in front of the console names it (CLIENT_IP_HEADER,
 * @harbinger/config/origin), which the API believes only with the token. Without a header configured, or naming
 * nobody, no address is forwarded, and the API counts the console's own address.
 */
export function forwardedClient(
  incoming: Pick<Headers, "get">,
  source: ClientSource,
  token: string,
): Record<string, string> {
  const ip = clientAddress(incoming, source);
  return ip ? { [internalTokenHeader]: token, [clientIpHeader]: ip } : { [internalTokenHeader]: token };
}
