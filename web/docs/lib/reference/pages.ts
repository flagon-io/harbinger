// Which addresses are the reference's pages, kept free of Next.js so node --test runs it as it is.

/** Whether a path is one of the reference's pages: its overview (/api/reference) or a group's (/api/reference/notes). */
export function isReferencePage(pathname: string): boolean {
  return /^\/api\/reference(\/[^/.]+)?\/?$/.test(pathname);
}

/** The reference's front page: its title and description, for its metadata and its card alike. */
export const referenceOverview = {
  title: "API reference",
  description: "Every operation the API has: what it takes, what it returns, and an example of each.",
  path: "/api/reference",
};
