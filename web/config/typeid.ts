// IDs as the API writes them: TypeIDs (internal/typeid), a lowercase prefix naming what the ID identifies, an
// underscore, and 26 characters of lowercase Crockford base32, such as user_01kc54x3swfmn9p7jcbnq7z2mv. The API refuses
// an ID of another type with 422, so a page checks one it takes from its URL before asking, and answers a malformed one
// with its own 404, as for one that doesn't exist.
//
// Kept free of Next.js, so node --test runs it as it is.

/** The prefix of each type of ID a web app reads from a URL or a page, as internal/typeid gives them out. */
export const idPrefixes = {
  agreement: "agreement",
  app: "app",
  applicationRecord: "apprecord",
  authorization: "grant",
  authorizationRequest: "authreq",
  complimentaryGrant: "compgrant",
  contact: "contact",
  booking: "booking",
  catalogItem: "item",
  conversation: "conv",
  customer: "customer",
  customerPlace: "place",
  customerRole: "custrole",
  dashboard: "dash",
  deal: "deal",
  delivery: "delivery",
  export: "export",
  file: "file",
  import: "import",
  invoice: "invoice",
  invitation: "invite",
  job: "job",
  jobLine: "jobline",
  paymentAccount: "payacct",
  paymentMethod: "paymethod",
  paymentSetup: "paysetup",
  occurrence: "occurrence",
  personalAccessToken: "pat",
  pipeline: "pipeline",
  proposal: "prop",
  quote: "quote",
  quoteLine: "quoteline",
  resource: "resource",
  routePlan: "routeplan",
  scimToken: "scimtoken",
  session: "session",
  team: "team",
  territory: "territory",
  user: "user",
  visit: "visit",
  visitEvent: "visitevent",
  webhook: "webhook",
  workflow: "workflow",
  workflowRun: "workflowrun",
  workspace: "workspace",
  workspaceAccessToken: "wat",
} as const;

export type IdPrefix = (typeof idPrefixes)[keyof typeof idPrefixes];

/** A suffix: 26 characters of the alphabet, the first at most 7 (no more than 128 bits). */
const suffix = "[0-7][0-9a-hjkmnp-tv-z]{25}";

/** Any ID, whatever its type: a prefix of lowercase letters and underscores, neither first nor last, then the suffix. */
const anyId = new RegExp(`^[a-z](?:[a-z_]{0,61}[a-z])?_${suffix}$`);

/** Whether id is an ID with exactly this prefix, and nothing that could be a path. */
export function isTypeId(prefix: IdPrefix, id: string): boolean {
  return new RegExp(`^${prefix}_${suffix}$`).test(id);
}

/** Whether s is an ID of any type: what a log's route template replaces with {id}. */
export function isAnyTypeId(s: string): boolean {
  return anyId.test(s);
}

/** Crockford's base32, lowercase, as a TypeID's suffix spells it. */
const alphabet = "0123456789abcdefghjkmnpqrstvwxyz";

/** A UUID's 16 bytes as a TypeID's suffix: 128 bits, big-endian, in 26 characters of 5 bits each, two leading zeros. */
export function typeIdSuffix(bytes: Uint8Array): string {
  if (bytes.length !== 16) {
    throw new Error("a TypeID's suffix is made from 16 bytes");
  }
  let n = BigInt(0);
  for (const b of bytes) {
    n = (n << BigInt(8)) | BigInt(b);
  }
  let out = "";
  for (let i = 0; i < 26; i++) {
    out = alphabet[Number(n & BigInt(31))] + out;
    n >>= BigInt(5);
  }
  return out;
}

/** A UUID's text form ("019b0a4e-8f3c-...") as a TypeID with this prefix. */
export function typeIdFromUuid(prefix: IdPrefix, uuid: string): string {
  const hex = uuid.replace(/-/g, "");
  if (!/^[0-9a-f]{32}$/i.test(hex)) {
    throw new Error("not a UUID");
  }
  const bytes = new Uint8Array(16);
  for (let i = 0; i < 16; i++) {
    bytes[i] = Number.parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  }
  return `${prefix}_${typeIdSuffix(bytes)}`;
}

/**
 * A new ID of this type, made by the client, as an offline app makes one for a record it creates (a UUIDv7: 48 bits of
 * the time in milliseconds, then random bits, with the version and variant set): the API takes it as the record's,
 * and the same ID sent again answers the record it made, never a second.
 */
export function newTypeId(prefix: IdPrefix, now: number = Date.now()): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  let time = now;
  for (let i = 5; i >= 0; i--) {
    bytes[i] = time % 256;
    time = Math.floor(time / 256);
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  return `${prefix}_${typeIdSuffix(bytes)}`;
}
