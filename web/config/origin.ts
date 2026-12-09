// The origin lock, as the API has it (internal/server/origin.go): each app takes requests only through the edge in front
// of it (Cloudflare), which proves itself by sending the environment's secret in a header, by a Transform Rule. A request
// without it came straight to Fly, around the edge's cache and protections, and with it the edge names the client.
// Kept free of Next.js, so node --test runs it as it is.

import { livenessPath, loadEnvironment, readinessPath } from "./index.ts";
import { log } from "./log.ts";

/** off checks nothing; report serves every request and logs those around the edge; enforce refuses them. */
export const originModes = ["enforce", "report", "off"] as const;
export type OriginMode = (typeof originModes)[number];
export type OriginLock = { mode: OriginMode; secret: string };

/** The header the edge sends the origin secret in. */
export const originSecretHeader = "Harbinger-Origin-Secret";
/** The header the edge names the client's address in, believed only from a request carrying the secret. */
export const connectingIpHeader = "CF-Connecting-IP";
/** The header Fly's proxy names the address that connected to it in, replacing any a client sent. */
export const flyClientIpHeader = "Fly-Client-IP";

const minSecret = 32;

/**
 * Reads ORIGIN_LOCK and ORIGIN_SECRET, and throws, so the app refuses to start, when they're missing or wrong. Outside
 * local and test ORIGIN_LOCK must say which mode (a deployment without an edge says off), so the lock is never off
 * because nobody set it; with report or enforce the secret is required, at least 32 characters. Locally and under
 * test, unset is off. The secret is never printed.
 */
export function originLock(env: Record<string, string | undefined>): OriginLock {
  const environment = loadEnvironment(env);
  const value = env.ORIGIN_LOCK;
  let mode: OriginMode;
  if (!value) {
    if (environment !== "local" && environment !== "test") {
      throw new Error("ORIGIN_LOCK is not set: enforce, report, or off without an edge in front");
    }
    mode = "off";
  } else if ((originModes as readonly string[]).includes(value)) {
    mode = value as OriginMode;
  } else {
    throw new Error(`ORIGIN_LOCK is not one of ${originModes.join(", ")}`);
  }
  if (mode === "off") return { mode, secret: "" };
  const secret = env.ORIGIN_SECRET ?? "";
  if (secret.length < minSecret) {
    throw new Error(`ORIGIN_SECRET is not set, or shorter than ${minSecret} characters: ORIGIN_LOCK ${mode} needs it`);
  }
  return { mode, secret };
}

/**
 * Whether a request came through the edge: the lock is on, and the secret header is exactly the secret, compared in
 * constant time. Sent twice, it reads as both joined, which is never the secret.
 */
export function throughEdge(headers: Pick<Headers, "get">, lock: OriginLock): boolean {
  const sent = headers.get(originSecretHeader);
  if (lock.mode === "off" || sent === null || sent.length !== lock.secret.length) return false;
  let diff = 0;
  for (let i = 0; i < sent.length; i++) {
    diff |= sent.charCodeAt(i) ^ lock.secret.charCodeAt(i);
  }
  return diff === 0;
}

// One address, IPv4 or IPv6, nothing else: a header sent twice reads as both joined, and names nobody.
const address = /^(?:[0-9]{1,3}(?:\.[0-9]{1,3}){3}|[0-9a-f:.]*:[0-9a-f:.]*)$/i;

/**
 * The client's address: the one the edge names, from a request that came through it, and otherwise the one Fly's
 * proxy saw. Null when neither says (locally). Never an address the client wrote itself.
 */
export function clientAddress(headers: Pick<Headers, "get">, lock: OriginLock): string | null {
  if (throughEdge(headers, lock)) {
    const client = headers.get(connectingIpHeader)?.trim();
    if (client && address.test(client)) return client;
  }
  const peer = headers.get(flyClientIpHeader)?.trim();
  return peer && address.test(peer) ? peer : null;
}

/**
 * What the lock does with a request: null to serve it, or the 403 to answer around the edge with enforce. Fly's checks
 * (the probes) reach the Machine directly, never through the edge, and are always served. With report, a request
 * around the edge is served and logged, saying only that: never the secret or what was sent in its place, never the
 * path.
 */
export function originRefusal(
  headers: Pick<Headers, "get">,
  pathname: string,
  lock: OriginLock,
  fields: Record<string, string> = {},
  write: typeof log = log,
): Response | null {
  if (lock.mode === "off" || pathname === livenessPath || pathname === readinessPath || throughEdge(headers, lock)) {
    return null;
  }
  if (lock.mode === "report") {
    write("WARN", "request not through the edge", { ...fields, origin_lock: lock.mode });
    return null;
  }
  return new Response("Reach Harbinger at its own address, not this one.\n", {
    status: 403,
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}
