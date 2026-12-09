// Which addresses are the reference's pages, kept free of Next.js so node --test runs it as it is.

/** Whether a path is one of the reference's pages: its overview (/api/reference) or a group's (/api/reference/notes). */
export function isReferencePage(pathname: string): boolean {
  return /^\/api\/reference(\/[^/.]+)?\/?$/.test(pathname);
}
