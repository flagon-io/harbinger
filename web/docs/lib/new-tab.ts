/**
 * The hosts a page's link opens a new tab for: the community chat's, a place a reader goes to and comes back from.
 * Every other link opens where it is, as the web's links do.
 */
export const newTabHosts: readonly string[] = ["discord.gg"];

/** Whether a link opens a new tab: an absolute address on one of newTabHosts. */
export function opensInNewTab(href: string): boolean {
  if (!URL.canParse(href)) return false;
  const url = new URL(href);
  return url.protocol === "https:" && newTabHosts.includes(url.host);
}
