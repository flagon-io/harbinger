// How long ago something happened, in coarse steps, and where a list's next page starts. Kept free of Next.js so
// node --test runs it as it is.

const HOUR = 3_600_000;
export const DAY = 24 * HOUR;

const STEPS: readonly [within: number, words: string][] = [
  [HOUR, "within the last hour"],
  [DAY, "within the last day"],
  [7 * DAY, "within the last week"],
  [30 * DAY, "within the last month"],
  [90 * DAY, "within the last 3 months"],
  [180 * DAY, "within the last 6 months"],
  [365 * DAY, "within the last year"],
];

/**
 * How long before now `at` was, in coarse steps ("within the last week", "more than a year ago"): the API records a
 * use to the minute, but whether a credential is still in use is what someone wants to know, and the words don't
 * depend on the reader's time zone, so the server can say them. A moment a little ahead (clocks differ) is "within
 * the last hour".
 */
export function within(at: string, now: number): string {
  const age = now - new Date(at).getTime();
  const step = STEPS.find(([limit]) => age < limit);
  return step ? step[1] : "more than a year ago";
}

/** Words begun as a sentence: "within the last week" on a line of its own is "Within the last week". */
export function sentence(words: string): string {
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/**
 * The cursor of a list's next page, from the URL in its Link header (rel="next"), so a page of the app can link to it
 * as ?cursor=: the API's public address isn't www's, so the URL itself can't be followed from the browser. Undefined on
 * the last page.
 */
export function cursorOf(next: string | undefined): string | undefined {
  if (!next) {
    return undefined;
  }
  try {
    return new URL(next, "http://api.invalid").searchParams.get("cursor") ?? undefined;
  } catch {
    return undefined;
  }
}

/** A list's path at the API, from its first page or at a cursor a page of the app was given (?cursor=). */
export function listPath(path: string, cursor: string | string[] | undefined): string {
  return typeof cursor === "string" && cursor !== "" ? `${path}?cursor=${encodeURIComponent(cursor)}` : path;
}
