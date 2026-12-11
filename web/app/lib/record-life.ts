// What every record's life shares (its tags, its tasks, its comments and timeline): how a record is named to the API,
// by its object's key and its ID, and where its page is in the app. Kept free of Next.js so node --test runs it as it is.

/** The objects whose records the app draws a record's life on, by the object's key. */
export const RECORD_OBJECTS = {
  customer: "customers.customer",
  contact: "contacts.contact",
  job: "fieldservice.job",
  deal: "sales.deal",
} as const;

export type RecordObject = (typeof RECORD_OBJECTS)[keyof typeof RECORD_OBJECTS];

/** A record as the API names it: its object's key and its ID; with its name in an answer ("" when it has none). */
export type RecordRef = { object: string; id: string; name?: string };

/** A workspace's address in the API. */
export function workspacePath(workspaceId: string): string {
  return `/workspaces/${encodeURIComponent(workspaceId)}`;
}

/**
 * A record's address in the API (/workspaces/{id}/objects/{object}/records/{recordId}), and anything under it:
 * recordLifePath(w, ref, "tags", tagId).
 */
export function recordLifePath(workspaceId: string, ref: RecordRef, ...segments: string[]): string {
  return [
    `${workspacePath(workspaceId)}/objects/${encodeURIComponent(ref.object)}/records/${encodeURIComponent(ref.id)}`,
    ...segments.map(encodeURIComponent),
  ].join("/");
}

const PAGES: Readonly<Record<string, string>> = {
  [RECORD_OBJECTS.customer]: "customers",
  [RECORD_OBJECTS.contact]: "contacts",
  [RECORD_OBJECTS.job]: "jobs",
  [RECORD_OBJECTS.deal]: "sales/deals",
};

/** A record's page in the app, under the workspace's slug; undefined for an object the app has no page for. */
export function recordHref(slug: string, ref: RecordRef): string | undefined {
  const page = Object.hasOwn(PAGES, ref.object) ? PAGES[ref.object] : undefined;
  return page === undefined ? undefined : `/${slug}/${page}/${encodeURIComponent(ref.id)}`;
}

const NOUNS: Readonly<Record<string, string>> = {
  [RECORD_OBJECTS.customer]: "customer",
  [RECORD_OBJECTS.contact]: "contact",
  [RECORD_OBJECTS.job]: "job",
  [RECORD_OBJECTS.deal]: "deal",
};

/** What a record is, in a word ("customer"); "record" for an object the app doesn't know. */
export function recordNoun(object: string): string {
  return Object.hasOwn(NOUNS, object) ? NOUNS[object] : "record";
}

/** A record's name as a line shows it: its own, or what it is when it has none ("A customer"). */
export function recordName(ref: RecordRef): string {
  const name = ref.name?.trim();
  if (name) {
    return name;
  }
  const noun = recordNoun(ref.object);
  return `A${/^[aeiou]/.test(noun) ? "n" : ""} ${noun}`;
}

/** Someone in the workspace, as a record's life names them: a member or a team, by ID. */
export type Person = { id: string; name: string };

/** A person's name by their ID, from the members (and teams) known; "Someone" for one who isn't, or no one. */
export function personName(people: ReadonlyMap<string, Person>, id: string | null | undefined): string {
  if (!id) {
    return "Someone";
  }
  return people.get(id)?.name ?? "Someone no longer here";
}
