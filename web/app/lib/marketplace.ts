// The marketplace, as the API shows it (GET /listing-categories, GET /workspaces/{id}/listings) and as its page reads
// its address: every view is a URL, its search and filters in the query, so a result can be linked to. Kept free of
// Next.js so node --test runs it as it is.

import type { AppKind } from "./apps.ts";

/** One of the install's categories, with how many published listings are in it. */
export type ListingCategory = { slug: string; name: string; summary: string; listings: number };

/** Who's behind a listed app: a workspace, or Harbinger, for its own. */
export type Publisher = { workspace_id: string | null; name: string; verified: boolean };

/** A published listing, as a workspace browsing the marketplace sees it. */
export type Listing = {
  id: string;
  slug: string;
  name: string;
  summary: string;
  description: string;
  /** the first is its primary category */
  categories: string[];
  kind: AppKind;
  by_harbinger: boolean;
  publisher: Publisher;
  featured: boolean;
  /** how many workspaces have it, rounded down to a bucket: 0, 10, 100, 1000 and so on */
  installations: number;
  published_at: string;
  /** its installation in this workspace, or null */
  installation_id: string | null;
  /** a foundation app: every workspace has it */
  included: boolean;
  progress: "" | "in-development" | "planned";
  adds: { records: string[]; pages: string[]; tools: string[]; extensions: string[] };
};

/** One revision of an app's listing: what its publisher submitted, and where review has it. */
export type ListingRevision = {
  id: string;
  app_id: string;
  state: "in_review" | "changes_requested" | "published" | "superseded";
  name: string;
  summary: string;
  description: string;
  categories: string[];
  /** the reviewer's reasons, when changes were asked for */
  reasons: string;
  submitted_by: string;
  created_at: string;
  decided_at: string | null;
};

export const publishers = ["official", "verified"] as const;
export const installedChoices = ["true", "false"] as const;
export const addsChoices = ["pages", "records", "tools", "extensions"] as const;
export const kinds = ["app", "bundle", "foundation"] as const;
export const sorts = ["installations", "recent", "name", "relevance"] as const;

/** The marketplace's view, from its address: a search, a category, and filters. Empty is none. */
export type MarketplaceQuery = {
  q: string;
  category: string;
  publisher: "" | (typeof publishers)[number];
  installed: "" | (typeof installedChoices)[number];
  adds: "" | (typeof addsChoices)[number];
  kind: "" | (typeof kinds)[number];
  sort: "" | (typeof sorts)[number];
};

/** The longest search the API takes. */
export const MAX_QUERY = 100;

/** The most listings one call asks for: the home's whole catalog, and any view's results. */
export const LISTINGS_LIMIT = 100;

type Params = Record<string, string | string[] | undefined>;

const one = (v: string | string[] | undefined) => (Array.isArray(v) ? (v[0] ?? "") : (v ?? "")).trim();

function choice<T extends string>(v: string, choices: readonly T[]): "" | T {
  return (choices as readonly string[]).includes(v) ? (v as T) : "";
}

/**
 * The view an address asks for: its search trimmed and cut to what the API takes, a category's slug as given (the
 * page checks it against the categories), and each filter only when it's one the marketplace has.
 */
export function marketplaceQuery(params: Params): MarketplaceQuery {
  return {
    q: one(params.q).slice(0, MAX_QUERY),
    category: /^[a-z0-9-]{1,60}$/.test(one(params.category)) ? one(params.category) : "",
    publisher: choice(one(params.publisher), publishers),
    installed: choice(one(params.installed), installedChoices),
    adds: choice(one(params.adds), addsChoices),
    kind: choice(one(params.kind), kinds),
    sort: choice(one(params.sort), sorts),
  };
}

/** Whether a search or any filter narrows the view (a category alone, or a sort, doesn't). */
export function narrowed(query: MarketplaceQuery): boolean {
  return query.q !== "" || query.publisher !== "" || query.installed !== "" || query.adds !== "" || query.kind !== "";
}

/** What the page shows: the home's curated sections, a category's listings, or results. */
export function view(query: MarketplaceQuery): "home" | "category" | "results" {
  if (narrowed(query)) {
    return "results";
  }
  return query.category ? "category" : query.sort ? "results" : "home";
}

const entries = (query: Partial<MarketplaceQuery>) =>
  (["q", "category", "publisher", "installed", "adds", "kind", "sort"] as const)
    .map((k): [string, string] => [k, query[k] ?? ""])
    .filter(([, v]) => v !== "");

/** The API's path for a view's listings: its search, category and filters, and how many. */
export function listingsPath(
  workspaceId: string,
  query: Partial<MarketplaceQuery>,
  more: { limit?: number; featured?: boolean } = {},
): string {
  const params = new URLSearchParams(entries(query));
  if (more.featured) {
    params.set("featured", "true");
  }
  params.set("limit", String(more.limit ?? LISTINGS_LIMIT));
  return `/workspaces/${encodeURIComponent(workspaceId)}/listings?${params}`;
}

/** The marketplace's address for a view: /<workspace>/apps, with its query. */
export function marketplaceHref(workspaceSlug: string, query: Partial<MarketplaceQuery> = {}): string {
  const params = new URLSearchParams(entries(query)).toString();
  return `/${workspaceSlug}/apps${params ? `?${params}` : ""}`;
}

/** The category whose installed apps are managed in the workspace's settings › Integrations. */
export const INTEGRATIONS = "integrations";

/**
 * Where a listing's card goes: its install screen, or, for an installed app whose primary category is Integrations (a
 * connector to an outside system), the workspace's settings › Integrations, where installed connectors are managed.
 */
export function listingHref(
  workspaceSlug: string,
  listing: Pick<Listing, "slug" | "categories" | "installation_id">,
): string {
  if (listing.installation_id !== null && listing.categories[0] === INTEGRATIONS) {
    return `/${workspaceSlug}/settings/integrations`;
  }
  return `/${workspaceSlug}/apps/${encodeURIComponent(listing.slug)}`;
}

/** The home's curated sections, from the whole catalog in the API's order. */
export type HomeSections = {
  featured: Listing[];
  recent: Listing[];
  bundles: Listing[];
  categories: { category: ListingCategory; listings: Listing[] }[];
};

/** How many listings each of the home's category sections shows, and the new ones. */
export const PER_CATEGORY = 4;
export const RECENT = 6;

/**
 * The home's sections: the featured listings, the most recently published, the bundles, then each category with
 * listings, its first few in the API's order (most installed first). A listing is in each of its categories.
 */
export function homeSections(listings: readonly Listing[], categories: readonly ListingCategory[]): HomeSections {
  const recent = [...listings]
    .sort((a, b) => b.published_at.localeCompare(a.published_at) || a.name.localeCompare(b.name))
    .slice(0, RECENT);
  return {
    featured: listings.filter((l) => l.featured),
    recent,
    bundles: listings.filter((l) => l.kind === "bundle"),
    categories: categories
      .map((category) => ({
        category,
        listings: listings.filter((l) => l.categories.includes(category.slug)).slice(0, PER_CATEGORY),
      }))
      .filter((c) => c.listings.length > 0),
  };
}

/** A listing's type line: what it is, and who it's by. */
export function typeLine(listing: Pick<Listing, "kind" | "by_harbinger" | "publisher">): string {
  if (listing.kind === "foundation") {
    return "Included in every workspace";
  }
  const what = listing.kind === "bundle" ? "Bundle" : "App";
  return `${what} by ${listing.by_harbinger ? "Harbinger" : listing.publisher.name || "its publisher"}`;
}

/** How many workspaces have it, as a card says it: never a small number. */
export function installationsLabel(n: number): string | null {
  return n >= 10 ? `${n.toLocaleString("en-US")}+ workspaces` : null;
}

/** The results' heading: how many, and for what search. */
export function resultsHeading(query: Pick<MarketplaceQuery, "q">, n: number, more: boolean): string {
  const count = `${n}${more ? "+" : ""}`;
  if (query.q) {
    return `${count} ${n === 1 && !more ? "result" : "results"} for “${query.q}”`;
  }
  return `${count} ${n === 1 && !more ? "app" : "apps"}`;
}

/** The sorts a view offers: relevance only with a search, which it's then the default of. */
export function sortOptions(query: Pick<MarketplaceQuery, "q">): { value: string; label: string }[] {
  return [
    ...(query.q ? [{ value: "", label: "Relevance" }] : []),
    { value: query.q ? "installations" : "", label: "Most installed" },
    { value: "recent", label: "Recently added" },
    { value: "name", label: "Name" },
  ];
}

/** A listing revision's state, as its app's page says it. */
export function revisionStateLabel(state: ListingRevision["state"]): string {
  switch (state) {
    case "in_review":
      return "In review";
    case "changes_requested":
      return "Changes requested";
    case "published":
      return "Published";
    case "superseded":
      return "Replaced by a later revision";
  }
}

/** The most categories a listing has: a primary one, and two more. */
export const MAX_CATEGORIES = 3;

/** A listing as its form sent it, as the API takes it (POST .../listing-revisions). */
export type ListingRevisionBody = { name: string; summary: string; description: string; categories: string[] };

/** What a listing's form sent: its texts trimmed, and its categories, the primary first, each once. */
export function listingRevisionBody(form: FormData): ListingRevisionBody {
  const text = (name: string) => {
    const v = form.get(name);
    return typeof v === "string" ? v.trim() : "";
  };
  const primary = text("primary_category");
  const more = form.getAll("categories").filter((c): c is string => typeof c === "string" && c !== "");
  return {
    name: text("name"),
    summary: text("summary"),
    description: text("description"),
    categories: [...new Set([primary, ...more].filter((c) => c !== ""))],
  };
}
