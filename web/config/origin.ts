// The origin lock, read and checked as the API reads it (internal/config/origin.go): each app takes requests only
// through the proxy in front of it, which proves itself by adding a secret (ORIGIN_SECRET) in a header of the
// deployment's choosing (ORIGIN_SECRET_HEADER).
//
// Kept free of Next.js, so node --test runs it as it is.

import { livenessPath, loadEnvironment, readinessPath } from "./index.ts";
import { log } from "./log.ts";

/** off checks nothing; report serves every request and logs those without the secret; enforce refuses them. */
export const originModes = ["enforce", "report", "off"] as const;
export type OriginMode = (typeof originModes)[number];
export type OriginLock = { mode: OriginMode; secret: string; header: string };

/** The header the edge names the client's address in, believed only from a request carrying the secret. */
export const connectingIpHeader = "CF-Connecting-IP";
/** The header Fly's proxy names the address that connected to it in, replacing any a client sent. */
export const flyClientIpHeader = "Fly-Client-IP";

const minSecret = 32;

// An HTTP field name: one or more of RFC 9110's token characters.
const fieldName = /^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/;

/**
 * Reads ORIGIN_LOCK, ORIGIN_SECRET and ORIGIN_SECRET_HEADER, and throws, so the app refuses to start, when they're
 * missing or wrong. Outside local ORIGIN_LOCK must say which mode, off included, so the lock is never off because
 * nobody set it; with report or enforce the secret (at least 32 characters) and its header are required. Locally,
 * unset is off. The secret is never printed.
 */
export function originLock(env: Record<string, string | undefined>): OriginLock {
  const environment = loadEnvironment(env);
  const value = env.ORIGIN_LOCK;
  let mode: OriginMode;
  if (!value) {
    if (environment !== "local") {
      throw new Error("ORIGIN_LOCK is not set: enforce, report, or off with nothing in front that can add a header");
    }
    mode = "off";
  } else if ((originModes as readonly string[]).includes(value)) {
    mode = value as OriginMode;
  } else {
    throw new Error(`ORIGIN_LOCK "${value}" is not one of ${originModes.join(", ")}`);
  }
  if (mode === "off") return { mode, secret: "", header: "" };
  const secret = env.ORIGIN_SECRET ?? "";
  if (secret.length < minSecret) {
    throw new Error(`ORIGIN_SECRET is not set, or shorter than ${minSecret} characters: ORIGIN_LOCK ${mode} needs it`);
  }
  const header = env.ORIGIN_SECRET_HEADER?.trim() ?? "";
  if (!fieldName.test(header)) {
    throw new Error(
      `ORIGIN_SECRET_HEADER is not a header name: ORIGIN_LOCK ${mode} needs the header the proxy in front sends ` +
        "ORIGIN_SECRET in, such as X-Origin-Secret",
    );
  }
  return { mode, secret, header };
}

/**
 * Whether a request proves it came through the proxy in front: the lock is on, and the secret's header is exactly the
 * secret, compared in constant time. Sent twice, it reads as both joined, which is never the secret.
 */
export function proven(headers: Pick<Headers, "get">, lock: OriginLock): boolean {
  if (lock.mode === "off") return false;
  const sent = headers.get(lock.header);
  if (sent === null || sent.length !== lock.secret.length) return false;
  let diff = 0;
  for (let i = 0; i < sent.length; i++) {
    diff |= sent.charCodeAt(i) ^ lock.secret.charCodeAt(i);
  }
  return diff === 0;
}

/**
 * What the lock does with a request: null to serve it, or the 403 to answer one without the secret with enforce. The
 * probes are always served: a platform's health checks reach the process directly. With report, a request without the
 * secret is served and logged, saying only that: never the secret or what was sent in its place, never the path.
 */
export function originRefusal(
  headers: Pick<Headers, "get">,
  pathname: string,
  lock: OriginLock,
  fields: Record<string, string> = {},
  write: typeof log = log,
): Response | null {
  if (lock.mode === "off" || pathname === livenessPath || pathname === readinessPath || proven(headers, lock)) {
    return null;
  }
  if (lock.mode === "report") {
    write("WARN", "request without the origin secret", { ...fields, origin_lock: lock.mode });
    return null;
  }
  return new Response("Reach Harbinger at its own address, not this one.\n", {
    status: 403,
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}

// One address, IPv4 or IPv6, nothing else: a header sent twice reads as both joined, and names nobody.
const address = /^(?:[0-9]{1,3}(?:\.[0-9]{1,3}){3}|[0-9a-f:.]*:[0-9a-f:.]*)$/i;

/**
 * The client's address: the one the edge names, from a request that proves it came through it, and otherwise the one
 * Fly's proxy saw. Null when neither says (locally). Never an address the client wrote itself.
 */
export function clientAddress(headers: Pick<Headers, "get">, lock: OriginLock): string | null {
  if (proven(headers, lock)) {
    const client = headers.get(connectingIpHeader)?.trim();
    if (client && address.test(client)) return client;
  }
  const peer = headers.get(flyClientIpHeader)?.trim();
  return peer && address.test(peer) ? peer : null;
}
