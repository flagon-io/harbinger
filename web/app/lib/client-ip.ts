// Who the app calls the API for, by address: the API limits sign-ins and codes by client network, and every call the
// app makes reaches it from the app's own address. Kept free of Next.js so node --test runs it as it is.

import { clientAddress, type OriginLock } from "@harbinger/config/origin";

/** The header the API reads a forwarded client's address from, believed only from Fly's private network. */
export const CLIENT_IP_HEADER = "Harbinger-Client-IP";

/**
 * The header carrying the person's address to the API: the address Cloudflare names, when the request the app is
 * serving proves it came through Cloudflare (lock), and otherwise the one Fly's proxy accepted the connection from,
 * replacing any they sent (@harbinger/config/origin). Without either (locally), nothing is forwarded, and the API
 * counts the app's own address.
 */
export function forwardedClient(incoming: Pick<Headers, "get">, lock: OriginLock): Record<string, string> {
  const ip = clientAddress(incoming, lock);
  return ip ? { [CLIENT_IP_HEADER]: ip } : {};
}
