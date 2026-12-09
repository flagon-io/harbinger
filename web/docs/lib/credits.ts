// A page's credits under its title (components/site/page-credits.tsx): who wrote it, linked to their GitHub profile
// when GitHub knows them, and its last change, linked to its commit. A history written before changes carried their
// commit (an older .page-history.json) still reads: its date and names without links.
import type { Change } from "./git-history.ts";
import { gitConfig } from "./shared.ts";

/** Someone credited on a page: their name, and their GitHub username when it's known. */
export interface Person {
  name: string;
  login?: string;
}

/** Who made a change. */
export function personOf(change: Change): Person {
  return change.login ? { name: change.author, login: change.login } : { name: change.author };
}

/** Whether two changes are one author's, so the credits name them once: by username where both have one. */
export function sameAuthor(a: Change, b: Change): boolean {
  return a.login && b.login ? a.login.toLowerCase() === b.login.toLowerCase() : a.author === b.author;
}

/** A change's commit on GitHub, or undefined for one without it. */
export function commitUrl(change: Partial<Change>): string | undefined {
  if (!change.sha || !/^[0-9a-f]{40,64}$/.test(change.sha)) return undefined;
  return `https://github.com/${gitConfig.user}/${gitConfig.repo}/commit/${change.sha}`;
}

/** Someone's profile on GitHub, or undefined when their username isn't known. */
export function profileUrl(person: Person): string | undefined {
  return person.login ? `https://github.com/${encodeURIComponent(person.login)}` : undefined;
}

/** The day a change was committed, as it was where it was committed: its date's own, never moved by a time zone. */
export function commitDay(iso: string): string {
  return new Intl.DateTimeFormat("en-US", { dateStyle: "medium", timeZone: "UTC" }).format(
    new Date(`${iso.slice(0, 10)}T00:00:00Z`),
  );
}
