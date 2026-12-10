// The console's gate (docs/engineering/operators.md#the-gate): who may even reach its sign-in, decided by each install
// before anything of the console's runs. The proxy (proxy.ts) asks it of every request but the probes; the API asks it
// again of every operator operation, so going around the console to the API meets the same gate.
//
// It fails closed: unset outside local, a network that doesn't parse, proxy missing anything it needs, a request it
// can't place, or an assertion it can't check, and it refuses. Kept free of Next.js, so node --test runs it as it is.

import { errors, jwtVerify, type JWTVerifyGetKey } from "jose";

import { loadEnvironment } from "@harbinger/config";
import { parseAddress } from "@harbinger/config/origin";

/** none lets anyone who reaches the host reach the sign-in; networks, the allowed networks alone; proxy, a signed assertion. */
export const gateModes = ["none", "networks", "proxy"] as const;
export type GateMode = (typeof gateModes)[number];

/** A network, as a CIDR: its address and its prefix's length. */
type Network = { bits: 32 | 128; value: bigint; length: number };

export type Gate =
  | { mode: "none" }
  | { mode: "networks"; networks: Network[] }
  | { mode: "proxy"; issuer: string; audience: string; keysUrl: string; header: string };

/** What each of the gate's settings takes, for the error that stops the console without it. */
export const gateTakes: Record<string, string> = {
  SUDO_GATE: "none, networks or proxy",
  SUDO_ALLOWED_NETWORKS: "the networks allowed, comma-separated CIDRs, such as 203.0.113.0/24,2001:db8::/48",
  SUDO_GATE_ISSUER: "the issuer of the proxy's signed assertions, such as https://proxy.example.com",
  SUDO_GATE_AUDIENCE: "the audience the proxy's assertions name for the console, such as harbinger-sudo",
  SUDO_GATE_KEYS_URL: "where the keys signing the proxy's assertions are, a JSON Web Key Set over https",
  SUDO_GATE_HEADER: "the header the proxy puts its signed assertion in, such as X-Proxy-Assertion",
};

// An HTTP field name: one or more of RFC 9110's token characters.
const fieldName = /^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/;

/** A CIDR (203.0.113.0/24), or null for anything else: a bare address is no network here, as the API has it. */
export function parseNetwork(entry: string): Network | null {
  const [addr, length, extra] = entry.trim().split("/");
  if (extra !== undefined || length === undefined || !/^(0|[1-9][0-9]{0,2})$/.test(length)) return null;
  const address = parseAddress(addr);
  if (!address) return null;
  // An IPv4-mapped network (::ffff:10.0.0.0/104) is the IPv4 one, as the address is.
  const n = Number(length) - (address.bits === 32 && addr.includes(":") ? 96 : 0);
  return n >= 0 && n <= address.bits ? { ...address, length: n } : null;
}

/**
 * Reads SUDO_GATE, required outside local (where unset is none), and what its mode needs: SUDO_ALLOWED_NETWORKS for
 * networks, every one a CIDR; SUDO_GATE_ISSUER, SUDO_GATE_AUDIENCE, SUDO_GATE_KEYS_URL (https, but for a loopback host
 * locally and in tests) and SUDO_GATE_HEADER for proxy. Throws on anything missing or wrong, naming the setting and what
 * it takes, never its value, so the console doesn't start.
 */
export function loadGate(env: Record<string, string | undefined>): Gate {
  const environment = loadEnvironment(env);
  const mode = env.SUDO_GATE?.trim() || (environment === "local" ? "none" : "");
  if (!mode) {
    throw new Error(`SUDO_GATE is not set in ${environment}: it takes ${gateTakes.SUDO_GATE}`);
  }
  switch (mode) {
    case "none":
      return { mode };
    case "networks": {
      const raw = env.SUDO_ALLOWED_NETWORKS?.trim() ?? "";
      if (!raw) {
        throw new Error(
          `SUDO_ALLOWED_NETWORKS is not set: SUDO_GATE=networks needs it, as ${gateTakes.SUDO_ALLOWED_NETWORKS}`,
        );
      }
      const networks = raw.split(",").map((entry, i) => {
        const network = parseNetwork(entry);
        if (!network) {
          throw new Error(
            `SUDO_ALLOWED_NETWORKS has a network that isn't a CIDR (number ${i + 1}): it takes ${gateTakes.SUDO_ALLOWED_NETWORKS}`,
          );
        }
        return network;
      });
      return { mode, networks };
    }
    case "proxy": {
      const read = (name: string) => {
        const value = env[name]?.trim() ?? "";
        if (!value) {
          throw new Error(`${name} is not set: SUDO_GATE=proxy needs it, as ${gateTakes[name]}`);
        }
        return value;
      };
      const issuer = read("SUDO_GATE_ISSUER");
      const audience = read("SUDO_GATE_AUDIENCE");
      const keysUrl = read("SUDO_GATE_KEYS_URL");
      const header = read("SUDO_GATE_HEADER");
      let url: URL | null = null;
      try {
        url = new URL(keysUrl);
      } catch {
        url = null;
      }
      const loopback = url && ["localhost", "127.0.0.1", "[::1]"].includes(url.hostname);
      const http = url?.protocol === "http:" && (environment === "local" || environment === "test" || loopback);
      if (!url || !url.host || (url.protocol !== "https:" && !http)) {
        throw new Error(`SUDO_GATE_KEYS_URL is not an https URL: it takes ${gateTakes.SUDO_GATE_KEYS_URL}`);
      }
      if (!fieldName.test(header)) {
        throw new Error(`SUDO_GATE_HEADER is not a header name: it takes ${gateTakes.SUDO_GATE_HEADER}`);
      }
      return { mode, issuer, audience, keysUrl, header: header.toLowerCase() };
    }
  }
  throw new Error(`SUDO_GATE is not none, networks or proxy: it takes ${gateTakes.SUDO_GATE}`);
}

/** What the gate says of a request: in, out (403), or not known while the proxy's keys can't be fetched (503). */
export type Admission = "admitted" | "refused" | "unavailable";

/** Whether address, the client's as the console finds it (clientAddress), is in one of networks. None found is out. */
export function inNetworks(address: string | null, networks: readonly Network[]): boolean {
  const a = address === null ? null : parseAddress(address);
  if (!a) return false;
  return networks.some((n) => {
    if (n.bits !== a.bits) return false;
    const shift = BigInt(n.bits - n.length);
    return a.value >> shift === n.value >> shift;
  });
}

/** Thrown by a key lookup when the keys themselves can't be had: the request can't be told, and isn't let in. */
export class KeysUnavailableError extends Error {
  constructor(cause: unknown) {
    super("the gate's keys can't be fetched", { cause });
    this.name = "KeysUnavailableError";
  }
}

/**
 * A key lookup that tells keys it can't fetch (KeysUnavailableError) from an assertion no key of theirs signed: the
 * first is 503 until they answer, the second is 403.
 */
export function guardedKeys(keys: JWTVerifyGetKey): JWTVerifyGetKey {
  return async (header, token) => {
    try {
      return await keys(header, token);
    } catch (err) {
      if (err instanceof errors.JWKSNoMatchingKey || err instanceof errors.JWKSMultipleMatchingKeys) throw err;
      throw new KeysUnavailableError(err);
    }
  };
}

/** The algorithms a proxy may sign with, as the API takes them. */
export const assertionAlgorithms = ["RS256", "ES256", "EdDSA"];

/**
 * Whether a proxy's assertion lets a request in: signed by one of its keys (keys, from SUDO_GATE_KEYS_URL), by its
 * issuer, for its audience, with an expiry, unexpired, allowing 30 seconds' skew, as the API checks it. No assertion,
 * or one that fails any of that, is refused; keys that can't be fetched, unavailable.
 */
export async function admitAssertion(
  assertion: string | null,
  gate: { issuer: string; audience: string },
  keys: JWTVerifyGetKey,
): Promise<Admission> {
  if (!assertion) return "refused";
  try {
    await jwtVerify(assertion, guardedKeys(keys), {
      issuer: gate.issuer,
      audience: gate.audience,
      algorithms: assertionAlgorithms,
      requiredClaims: ["exp"],
      clockTolerance: 30,
    });
    return "admitted";
  } catch (err) {
    return err instanceof KeysUnavailableError ? "unavailable" : "refused";
  }
}

/**
 * Whether a request is inside the gate: any, with none; one from an allowed network, by its client's address (null:
 * none found, which is out); or one carrying the proxy's assertion in its header (keys checks it). Never anything else.
 */
export async function admit(
  gate: Gate,
  request: { headers: Pick<Headers, "get">; clientAddress: string | null },
  keys: () => JWTVerifyGetKey,
): Promise<Admission> {
  switch (gate.mode) {
    case "none":
      return "admitted";
    case "networks":
      return inNetworks(request.clientAddress, gate.networks) ? "admitted" : "refused";
    case "proxy":
      return admitAssertion(request.headers.get(gate.header), gate, keys());
  }
}

/**
 * The proxy's assertion, from its header, for the API, which checks the gate again: what each call to it carries as
 * Harbinger-Gate-Assertion. Only with the proxy gate, and only from the header the install names.
 */
export function gateAssertion(gate: Gate, headers: Pick<Headers, "get">): string | null {
  return gate.mode === "proxy" ? headers.get(gate.header) : null;
}

/**
 * Fetches the proxy's keys once, as the console starts, so one whose keys can't be fetched doesn't start: the gate
 * fails closed, as the API's does. Throws saying what's wrong, never the URL.
 */
export async function checkKeys(url: string, fetcher: typeof fetch = fetch): Promise<void> {
  let res: Response;
  try {
    res = await fetcher(url, { headers: { Accept: "application/json" }, signal: AbortSignal.timeout(5000) });
  } catch {
    throw new Error("SUDO_GATE_KEYS_URL can't be fetched: the console's gate needs its keys");
  }
  if (res.status !== 200) {
    throw new Error(`SUDO_GATE_KEYS_URL answered ${res.status}: the console's gate needs its keys`);
  }
  let set: unknown;
  try {
    set = await res.json();
  } catch {
    set = null;
  }
  const list = (set as { keys?: unknown } | null)?.keys;
  if (!Array.isArray(list) || list.length === 0) {
    throw new Error("SUDO_GATE_KEYS_URL holds no keys: it takes a JSON Web Key Set");
  }
}

/** The header the console passes the proxy's assertion to the API in (internal/sudogate). */
export const assertionHeader = "Harbinger-Gate-Assertion";

/** What a request outside the gate is answered with, and one the gate can't tell while its keys can't be fetched. */
export function gateRefusal(admission: Exclude<Admission, "admitted">): {
  status: number;
  title: string;
  body: string;
} {
  return admission === "refused"
    ? {
        status: 403,
        title: "This console isn't open to you here",
        body: "This install's operators' console is reached only from where its operators work. If you're one of them, reach it the way your install says, and try again.",
      }
    : {
        status: 503,
        title: "The console can't check who's here right now",
        body: "Its gate can't be checked just now, so nothing is let through. Try again in a minute.",
      };
}

/** A plain page saying a request is outside the gate: no script, no style, nothing of the console's. */
export function gatePage(admission: Exclude<Admission, "admitted">): string {
  const { title, body } = gateRefusal(admission);
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>${title}</title>
</head>
<body>
<main id="content">
<h1>${title}</h1>
<p>${body}</p>
</main>
</body>
</html>
`;
}
