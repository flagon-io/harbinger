import { type Method, methods } from "./reference/operations.ts";
import type { OperationResult } from "./reference/search.ts";
import { sectionOf } from "./sections.ts";

// The site's search, as the dialog shows it: the index's records (a page, then what matched in it) and the API
// reference's, made into hits grouped by section, each with its breadcrumb and, where the index has one, a snippet
// around what matched. Pure, so the route and the dialog share it and its tests need no server.

/** A record as the index answers it: a page, one of its headings, or a paragraph under one. */
export interface IndexRecord {
  id: string;
  url: string;
  type: "page" | "heading" | "text";
  content: string;
  breadcrumbs?: string[];
  /** set on a table's row, whose content is the table's header and that row */
  table?: string;
}

/** What the index doesn't answer about a page: its title, its description, and its headings' text by anchor. */
export interface PageInfo {
  title: string;
  description?: string;
  headings: Record<string, string>;
}

export interface SearchHit {
  id: string;
  kind: "page" | "heading" | "operation";
  title: string;
  url: string;
  /** where it is, from its section down to the page it's on: Engineering › Architecture */
  breadcrumbs: string[];
  /** a line around what matched, as plain text */
  snippet?: string;
  /** an operation's method and path */
  method?: Method;
  path?: string;
}

export interface SearchGroup {
  section: string;
  hits: SearchHit[];
}

export const referenceSection = "API reference";

export const limits = {
  /** headings shown under a page */
  headingsPerPage: 3,
  /** hits shown in a section */
  perSection: 6,
  /** hits shown in all */
  total: 30,
  /** a snippet's length, in characters */
  snippet: 140,
};

/** The query's words, lowercased: what a hit's text is highlighted by. */
export function queryWords(query: string): string[] {
  return [...new Set(query.toLowerCase().split(/\s+/).filter(Boolean))];
}

/** Text in parts, each a match of one of the query's words or not, for highlighting. */
export function highlightParts(text: string, query: string): { text: string; match: boolean }[] {
  const words = queryWords(query).sort((a, b) => b.length - a.length);
  if (words.length === 0 || !text) return text ? [{ text, match: false }] : [];
  const pattern = new RegExp(`(${words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|")})`, "gi");
  return text
    .split(pattern)
    .filter((part) => part !== "")
    .map((part) => ({ text: part, match: words.includes(part.toLowerCase()) }));
}

// Markdown's marks, taken out of a paragraph so it reads as text: images as their alt text, links as theirs, and no
// emphasis or code ticks. A lone * or _ stays: it's as likely a word's (snake_case) as emphasis.
function plain(markdown: string): string {
  return markdown
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/\*\*|__|`/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

// A table's row, as its cells: the last row of the markdown table the index keeps for it.
function tableRow(markdown: string): string {
  const rows = markdown.split("\n").filter((line) => line.trim().startsWith("|") && !/^\s*\|[\s|:-]+\|\s*$/.test(line));
  const row = rows.at(-1) ?? "";
  return row
    .split("|")
    .map((cell) => cell.trim())
    .filter(Boolean)
    .join(" · ");
}

/**
 * A record's text as a snippet: plain, and cut to a window around the first word of the query it holds. Undefined for
 * what isn't prose a reader would recognize, such as a component's tag in a page's source.
 */
export function snippet(record: Pick<IndexRecord, "content" | "table">, query: string, max = limits.snippet) {
  const source = record.content.trim();
  if (/^<[A-Za-z][^>]*\/?>$/.test(source) || /^<[A-Z]/.test(source)) return undefined;
  const text = plain(record.table !== undefined || source.startsWith("|") ? tableRow(source) : source);
  if (!text) return undefined;
  const lower = text.toLowerCase();
  const at = Math.min(
    ...queryWords(query)
      .map((w) => lower.indexOf(w))
      .filter((i) => i >= 0),
    Infinity,
  );
  let start = 0;
  if (Number.isFinite(at) && at > max / 3) {
    const space = text.lastIndexOf(" ", at - Math.floor(max / 4));
    start = space > 0 ? space + 1 : 0;
  }
  let end = Math.min(text.length, start + max);
  if (end < text.length) {
    const space = text.lastIndexOf(" ", end);
    if (space > start) end = space;
  }
  const cut = end < text.length;
  const body = text.slice(start, end);
  return `${start > 0 ? "…" : ""}${cut ? `${body.replace(/[\s,.;:]+$/, "")}…` : body}`;
}

// A page's breadcrumb from the index's, which starts at the tree's root: from its section down, or the section alone.
function crumbs(url: string, fromIndex: string[] | undefined): string[] {
  const section = sectionOf(url)?.title;
  if (!section) return fromIndex?.slice(1) ?? [];
  const at = fromIndex?.indexOf(section) ?? -1;
  return at >= 0 ? fromIndex!.slice(at) : [section];
}

// A page's description, as the snippet of a page whose own text didn't match.
function description(text: string | undefined, query: string): string | undefined {
  return text ? snippet({ content: text }, query) : undefined;
}

interface Entry {
  page: SearchHit;
  headings: Map<string, SearchHit>;
  matched: boolean;
}

// The index's records as pages, each with the headings that matched in it: a paragraph's match becomes its heading's
// hit, with the paragraph as its snippet, and one before any heading becomes the page's snippet. A page whose only
// matches aren't prose (a component's tag) is left out, unless its title matches.
function pageHits(records: IndexRecord[], query: string, page: (url: string) => PageInfo | undefined): SearchHit[][] {
  const entries = new Map<string, Entry>();
  const words = queryWords(query);
  for (const record of records) {
    const [pageUrl, anchor] = record.url.split("#");
    let entry = entries.get(pageUrl);
    if (!entry) {
      const info = page(pageUrl);
      const title = info?.title ?? (record.type === "page" ? record.content : pageUrl);
      entry = {
        page: { id: pageUrl, kind: "page", title, url: pageUrl, breadcrumbs: crumbs(pageUrl, record.breadcrumbs) },
        headings: new Map(),
        matched: words.some((w) => title.toLowerCase().includes(w)),
      };
      entries.set(pageUrl, entry);
    }
    if (record.type === "page") {
      entry.page.breadcrumbs = crumbs(pageUrl, record.breadcrumbs);
      continue;
    }
    const text = record.type === "text" ? snippet(record, query) : undefined;
    if (record.type === "text" && text === undefined) continue;
    entry.matched = true;
    if (!anchor) {
      entry.page.snippet ??= text;
      continue;
    }
    let heading = entry.headings.get(anchor);
    if (!heading) {
      heading = {
        id: `${pageUrl}#${anchor}`,
        kind: "heading",
        title: record.type === "heading" ? record.content : (page(pageUrl)?.headings[anchor] ?? anchor),
        url: `${pageUrl}#${anchor}`,
        breadcrumbs: [],
      };
      entry.headings.set(anchor, heading);
    }
    heading.snippet ??= text;
  }
  return [...entries.values()]
    .filter((e) => e.matched)
    .map((e) => [
      { ...e.page, snippet: e.page.snippet ?? description(page(e.page.url)?.description, query) },
      ...[...e.headings.values()]
        .slice(0, limits.headingsPerPage)
        .map((h) => ({ ...h, breadcrumbs: [...e.page.breadcrumbs, e.page.title] })),
    ]);
}

function referenceHits(results: OperationResult[]): SearchHit[] {
  return results.map((r) => ({
    id: r.id,
    kind: r.method ? "operation" : "page",
    title: r.method ? (r.content.split(" · ")[0] ?? r.content) : r.content,
    url: r.url,
    breadcrumbs: r.breadcrumbs,
    snippet: r.description ? plain(r.description).split(/(?<=\.)\s/)[0] : undefined,
    method: r.method,
    path: r.path,
  }));
}

/** Whether a query reads as an endpoint (a method, or a path), which puts the API reference first. */
export function looksLikeEndpoint(query: string): boolean {
  const first = query.trim().split(/\s+/)[0]?.toLowerCase() ?? "";
  return first.startsWith("/") || (methods as readonly string[]).includes(first);
}

/**
 * The search's results as the dialog shows them: grouped by section, in the order of each section's best hit (the API
 * reference's last, or first for a query that reads as an endpoint), each page followed by its headings, and capped.
 */
export function groupResults(
  records: IndexRecord[],
  reference: OperationResult[],
  query: string,
  page: (url: string) => PageInfo | undefined,
): SearchGroup[] {
  const groups = new Map<string, SearchHit[]>();
  for (const hits of pageHits(records, query, page)) {
    const section = hits[0].breadcrumbs[0] ?? "Docs";
    const group = groups.get(section) ?? [];
    groups.set(section, [...group, ...hits]);
  }
  const result: SearchGroup[] = [...groups].map(([section, hits]) => ({ section, hits }));
  const api = referenceHits(reference);
  if (api.length > 0) {
    const group = { section: referenceSection, hits: api };
    if (looksLikeEndpoint(query)) result.unshift(group);
    else result.push(group);
  }
  let left = limits.total;
  return result
    .map((g) => {
      const hits = g.hits.slice(0, Math.min(limits.perSection, left));
      left -= hits.length;
      return { ...g, hits };
    })
    .filter((g) => g.hits.length > 0);
}

/**
 * The results naming this environment's addresses: the index is built from the pages as written, naming
 * production's, and each page shows this environment's (lib/rehype-hosts.ts). localize is given a text and the page
 * its hit is on, so a page that keeps its addresses as written keeps them in its hits too.
 */
export function localizeGroups(groups: SearchGroup[], localize: (text: string, page: string) => string): SearchGroup[] {
  return groups.map((g) => ({
    ...g,
    hits: g.hits.map((hit) => {
      const words = (text: string) => localize(text, hit.url.split(/[#?]/)[0]);
      return {
        ...hit,
        title: words(hit.title),
        breadcrumbs: hit.breadcrumbs.map(words),
        ...(hit.snippet === undefined ? {} : { snippet: words(hit.snippet) }),
      };
    }),
  }));
}
