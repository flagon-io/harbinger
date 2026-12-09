// Who the app calls the API for, by address: the API limits sign-ins and codes by client network, and every call the
// app makes reaches it from the app's own address. Kept free of Next.js so node --test runs it as it is.

/** The header the API reads a forwarded client's address from, believed only from Fly's private network. */
export const CLIENT_IP_HEADER = "Harbinger-Client-IP";

/**
 * The header carrying the person's address to the API: the Fly-Client-IP Fly's proxy set on the request the app is
 * serving, the address it accepted the person's connection from, replacing any they sent. Without it (locally),
 * nothing is forwarded, and the API counts the app's own address.
 */
export function forwardedClient(incoming: Pick<Headers, "get">): Record<string, string> {
  const ip = incoming.get("fly-client-ip")?.trim();
  return ip ? { [CLIENT_IP_HEADER]: ip } : {};
}
