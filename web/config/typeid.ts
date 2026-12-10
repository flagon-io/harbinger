// IDs as the API writes them: TypeIDs (internal/typeid), a lowercase prefix naming what the ID identifies, an
// underscore, and 26 characters of lowercase Crockford base32, such as user_01kc54x3swfmn9p7jcbnq7z2mv. The API refuses
// an ID of another type with 422, so a page checks one it takes from its URL before asking, and answers a malformed one
// with its own 404, as for one that doesn't exist.
//
// Kept free of Next.js, so node --test runs it as it is.

/** The prefix of each type of ID a web app reads from a URL or a page, as internal/typeid gives them out. */
export const idPrefixes = {
  app: "app",
  authorization: "grant",
  authorizationRequest: "authreq",
  contact: "contact",
  booking: "booking",
  catalogItem: "item",
  conversation: "conv",
  customer: "customer",
  customerPlace: "place",
  customerRole: "custrole",
  deal: "deal",
  delivery: "delivery",
  export: "export",
  import: "import",
  invitation: "invite",
  job: "job",
  jobLine: "jobline",
  personalAccessToken: "pat",
  pipeline: "pipeline",
  proposal: "prop",
  resource: "resource",
  scimToken: "scimtoken",
  session: "session",
  team: "team",
  user: "user",
  webhook: "webhook",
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
