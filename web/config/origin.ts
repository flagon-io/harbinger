// What's in front of each app, as the deployment says, read and checked as the API reads it (internal/config):
//
// - The origin lock (ORIGIN_LOCK, ORIGIN_SECRET, ORIGIN_SECRET_HEADER): the app takes requests only through the proxy in
//   front of it, which proves itself by adding a secret in a header of the deployment's choosing.
// - Where a request's client address comes from (CLIENT_IP_HEADER, TRUSTED_PROXIES): the header the proxy in front
//   names the client in, or none.
// - The internal token (INTERNAL_TOKEN), which an app's calls to the API carry: the API believes the address the app
//   forwards only with it, and lets its calls past its own lock.
//
// Kept free of Next.js, so node --test runs it as it is.

import { livenessPath, loadEnvironment, readinessPath } from "./index.ts";
import { log } from "./log.ts";

/** off checks nothing; report serves every request and logs those without the secret; enforce refuses them. */
export const originModes = ["enforce", "report", "off"] as const;
export type OriginMode = (typeof originModes)[number];
export type OriginLock = { mode: OriginMode; secret: string; header: string };

/** The header an app forwards the person's address to the API in, believed only with the internal token. */
export const clientIpHeader = "Harbinger-Client-IP";
/** The header an app sends the internal token to the API in. */
export const internalTokenHeader = "Harbinger-Internal-Token";
/** The internal token locally, where INTERNAL_TOKEN is unset: the API's stand-in too (internal/config). */
export const localInternalToken = "local-internal-token-never-used-when-deployed";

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

/** An address, as a number of its family's width. IPv4-mapped IPv6 addresses are IPv4, as the API has them. */
type Address = { bits: 32 | 128; value: bigint };
type Prefix = { address: Address; length: number };

/** Where a request's client address comes from: the header the proxy in front names it in, or none. */
export type ClientSource = { header: string | null; trustedProxies: Prefix[] };

// BigInt() rather than literals: the apps' TypeScript targets an ES version before them.
const [b0, b8, b16, b32] = [BigInt(0), BigInt(8), BigInt(16), BigInt(32)];
const low32 = BigInt(0xffffffff);
const mapped = BigInt(0xffff);

function parseIPv4(s: string): bigint | null {
  const parts = s.split(".");
  if (parts.length !== 4) return null;
  let value = b0;
  for (const p of parts) {
    if (!/^(0|[1-9][0-9]{0,2})$/.test(p) || Number(p) > 255) return null;
    value = (value << b8) | BigInt(p);
  }
  return value;
}

/** Parses an IPv4 or IPv6 address, any zone dropped; null for anything else. */
export function parseAddress(input: string): Address | null {
  const s = input.trim().replace(/%.*$/, "");
  const v4 = parseIPv4(s);
  if (v4 !== null) return { bits: 32, value: v4 };
  if (!s.includes(":")) return null;
  let groups: string[];
  let tail: bigint | null = null; // an IPv4 address in the last 32 bits (::ffff:192.0.2.1)
  let rest = s;
  const lastColon = s.lastIndexOf(":");
  if (s.slice(lastColon + 1).includes(".")) {
    tail = parseIPv4(s.slice(lastColon + 1));
    if (tail === null) return null;
    rest = s.slice(0, lastColon + 1) + "0:0";
  }
  const halves = rest.split("::");
  if (halves.length > 2) return null;
  const split = (h: string) => (h === "" ? [] : h.split(":"));
  if (halves.length === 2) {
    const head = split(halves[0]);
    const end = split(halves[1]);
    if (head.length + end.length > 7) return null;
    groups = [...head, ...Array<string>(8 - head.length - end.length).fill("0"), ...end];
  } else {
    groups = split(rest);
  }
  if (groups.length !== 8) return null;
  let value = b0;
  for (const g of groups) {
    if (!/^[0-9a-f]{1,4}$/i.test(g)) return null;
    value = (value << b16) | BigInt(parseInt(g, 16));
  }
  if (tail !== null) value = ((value >> b32) << b32) | tail;
  if (value >> b32 === mapped) return { bits: 32, value: value & low32 };
  return { bits: 128, value };
}

function parsePrefix(entry: string): Prefix | null {
  const [addr, length, extra] = entry.split("/");
  if (extra !== undefined) return null;
  const address = parseAddress(addr);
  if (!address) return null;
  if (length === undefined) return { address, length: address.bits };
  if (!/^(0|[1-9][0-9]{0,2})$/.test(length)) return null;
  // An IPv4-mapped network (::ffff:10.0.0.0/104) is the IPv4 one, as the address is.
  const n = Number(length) - (address.bits === 32 && addr.includes(":") ? 96 : 0);
  return n >= 0 && n <= address.bits ? { address, length: n } : null;
}

function contains(p: Prefix, a: Address): boolean {
  if (p.address.bits !== a.bits) return false;
  const shift = BigInt(a.bits - p.length);
  return a.value >> shift === p.address.value >> shift;
}

/**
 * Reads CLIENT_IP_HEADER and TRUSTED_PROXIES, and throws, so the app refuses to start, when they're missing or wrong.
 * Outside local CLIENT_IP_HEADER must say where the client's address is, a header's name or none, so it's never a
 * guess, and a header needs TRUSTED_PROXIES. Locally, unset is none.
 */
export function clientSource(env: Record<string, string | undefined>): ClientSource {
  const environment = loadEnvironment(env);
  let header = env.CLIENT_IP_HEADER?.trim() ?? "";
  if (!header) {
    if (environment !== "local") {
      throw new Error(
        "CLIENT_IP_HEADER is not set: none (the connection's address), or the header the proxy in front names the " +
          "client in, such as X-Forwarded-For, X-Real-IP or CF-Connecting-IP",
      );
    }
    header = "none";
  }
  const proxies = env.TRUSTED_PROXIES?.trim() ?? "";
  if (header.toLowerCase() === "none") {
    if (proxies) {
      throw new Error(
        "TRUSTED_PROXIES is set, but CLIENT_IP_HEADER is none: name the header the proxies set, or leave " +
          "TRUSTED_PROXIES unset",
      );
    }
    return { header: null, trustedProxies: [] };
  }
  if (!fieldName.test(header)) {
    throw new Error(`CLIENT_IP_HEADER "${header}" is not a header name: none, or a name such as X-Forwarded-For`);
  }
  if (header.toLowerCase() === clientIpHeader.toLowerCase()) {
    throw new Error(
      `CLIENT_IP_HEADER can't be ${clientIpHeader}: the app forwards people's addresses in it, believed only with ` +
        "INTERNAL_TOKEN",
    );
  }
  if (!proxies) {
    throw new Error(
      `TRUSTED_PROXIES is not set: the networks the proxies that set ${header} connect from, comma-separated CIDRs ` +
        "(10.0.0.0/8,192.168.1.10/32), or 0.0.0.0/0,::/0 when nothing but the proxy can reach this process",
    );
  }
  const trustedProxies = proxies.split(",").map((raw) => {
    const entry = raw.trim();
    const prefix = parsePrefix(entry);
    if (!prefix) {
      throw new Error(`TRUSTED_PROXIES entry "${entry}" is neither a CIDR (10.0.0.0/8) nor an address`);
    }
    return prefix;
  });
  return { header: header.toLowerCase(), trustedProxies };
}

/**
 * The client's address, as the proxy in front names it, or null. Next.js doesn't give an app the connection's own
 * address, so an app can't check the connection is a trusted proxy's, as the API does: it believes the header from
 * any connection, which is why a deployment names a header only when nothing but the proxy reaches the app (or with
 * the origin lock enforced). With X-Forwarded-For, the right-most address that isn't a trusted proxy's, since every
 * proxy appends the address it took the request from; an entry that isn't an address stops the walk at the last one
 * that was. Any other header is one address: sent twice, it reads as both joined, and names nobody.
 */
export function clientAddress(headers: Pick<Headers, "get">, source: ClientSource): string | null {
  if (!source.header) return null;
  const value = headers.get(source.header);
  if (value === null) return null;
  if (source.header !== "x-forwarded-for") {
    return parseAddress(value) ? value.trim() : null;
  }
  let client: string | null = null;
  for (const hop of value.split(",").reverse()) {
    const address = parseAddress(hop);
    if (!address) return client;
    client = hop.trim();
    if (!source.trustedProxies.some((p) => contains(p, address))) return client;
  }
  return client;
}

/**
 * Reads INTERNAL_TOKEN, the environment's internal token, the same as the API's, and throws, so the app refuses to
 * start, when it's missing outside local or shorter than 32 characters. Locally, unset is the API's stand-in. Never
 * printed.
 */
export function internalToken(env: Record<string, string | undefined>): string {
  const environment = loadEnvironment(env);
  const token = env.INTERNAL_TOKEN ?? "";
  if (!token && environment === "local") return localInternalToken;
  if (token.length < minSecret) {
    throw new Error(
      `INTERNAL_TOKEN is not set, or shorter than ${minSecret} characters: the app's calls to the API carry it, ` +
        "the same as the API's",
    );
  }
  return token;
}
