// Every page is one kind of documentation, and has an owner; a page that can drift carries the date it was last
// reviewed, and goes stale once that's older than its kind allows. The kinds are Diátaxis's; the windows are the
// playbook's: six months for how-to guides, a year for explanation. It sets none for reference or tutorials, so
// neither needs a date, though either may carry one.
//
// Two checks, kept apart. A page's fields must be there and well formed: freshness.test.ts fails a change without
// them. Whether a page has gone stale is never a reason to fail a change: a weekly workflow (docs-freshness.yml) asks
// scripts/stale-pages.mjs which pages are, and opens an issue for each page's owner.

/** What a page is for: one kind per page. */
export const kinds = ["tutorial", "how-to", "reference", "explanation"] as const;
export type Kind = (typeof kinds)[number];

/** How many months a page of each kind may go between reviews; a kind not here needs no date. */
export const reviewWindowMonths: Partial<Record<Kind, number>> = { "how-to": 6, explanation: 12 };

/** An owner: a GitHub user or team, as CODEOWNERS names them (@someone, @org/team). */
export const ownerPattern = /^@[\w-]+(\/[\w-]+)?$/;

const day = 86_400_000;

/** A page's frontmatter, as written: owner, kind and reviewed (YYYY-MM-DD). */
export interface Freshness {
  kind?: string;
  owner?: string;
  reviewed?: string;
}

/** A YYYY-MM-DD date, at midnight UTC, or undefined for anything else. */
function parseDate(value: string): Date | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return undefined;
  const date = new Date(`${value}T00:00:00Z`);
  return Number.isNaN(date.getTime()) || date.toISOString().slice(0, 10) !== value ? undefined : date;
}

/** The last day a page is fresh: its review date plus its window, in whole months. It's stale the day after. */
export function staleAfter(reviewed: Date, months: number): Date {
  const due = new Date(reviewed);
  due.setUTCMonth(due.getUTCMonth() + months);
  return due;
}

/**
 * What's missing or malformed in a page's kind, owner and review date: nothing, for a page that's in order. Never
 * whether it's stale. A date up to a day ahead is today somewhere, and allowed.
 */
export function metadataProblems(page: Freshness, today: Date): string[] {
  const problems: string[] = [];
  if (!kinds.includes(page.kind as Kind)) problems.push(`its kind must be one of ${kinds.join(", ")}`);
  if (!page.owner) problems.push("it has no owner");
  else if (!ownerPattern.test(page.owner)) problems.push(`its owner, ${page.owner}, isn't a GitHub user or team`);

  if (page.reviewed === undefined) {
    if (reviewWindowMonths[page.kind as Kind]) problems.push(`as ${page.kind}, it needs the date it was last reviewed`);
    return problems;
  }
  const reviewed = parseDate(page.reviewed);
  if (!reviewed) {
    problems.push(`its reviewed date, ${page.reviewed}, isn't a date (YYYY-MM-DD)`);
  } else if (reviewed.getTime() > today.getTime() + day) {
    problems.push(`its reviewed date, ${page.reviewed}, is in the future`);
  }
  return problems;
}

/**
 * Whether a page has gone stale as of today, and the last day it was fresh: stale once its review date is older than
 * its kind's window. A kind without a window, or a page without a well-formed date, is never stale here (the
 * metadata check is what catches a missing or malformed one).
 */
export function staleness(
  page: Freshness,
  today: Date,
): { stale: false } | { stale: true; due: string; months: number } {
  const months = reviewWindowMonths[page.kind as Kind];
  const reviewed = page.reviewed === undefined ? undefined : parseDate(page.reviewed);
  if (!months || !reviewed) return { stale: false };
  const due = staleAfter(reviewed, months);
  if (due.getTime() + day > today.getTime()) return { stale: false };
  return { stale: true, due: due.toISOString().slice(0, 10), months };
}
