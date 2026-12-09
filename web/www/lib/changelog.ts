// What's changed, for the people who use Harbinger: the changelog page lists these, newest first. Every commit is on
// GitHub; this is the version a person reads. Adding an entry is adding an object at the top. Kept free of Next.js and
// React so node --test runs it as it is.

export type ChangelogEntry = {
  /** The day it shipped, as YYYY-MM-DD (UTC): also the entry's anchor on the page. */
  date: string;
  title: string;
  /** A sentence or two on what it means for someone using Harbinger. */
  summary: string;
  /** What arrived, each a short line. */
  items: string[];
};

export const changelog: ChangelogEntry[] = [
  {
    date: "2026-12-08",
    title: "The first public foundations",
    summary:
      "The core every module will build on: you can sign up, make a workspace, and reach it from your own code or an agent.",
    items: [
      "Accounts: sign up and in, with sessions you can see and end, and more than one email address.",
      "Workspaces, each isolated by the database, with people who can belong to several.",
      "Settings for your profile, appearance, security, sessions, access tokens and workspaces.",
      "The API, every operation documented, with its reference rendered in the docs.",
      "An MCP server, so an agent can work with Harbinger through the same API.",
    ],
  },
];

/** An entry's date as people read it ("December 8, 2026"), in UTC, so it's the same day wherever it's rendered. */
export function formatChangelogDate(date: string): string {
  return new Date(`${date}T00:00:00Z`).toLocaleDateString("en-US", {
    year: "numeric",
    month: "long",
    day: "numeric",
    timeZone: "UTC",
  });
}
