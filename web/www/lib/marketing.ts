// The site's public pages and the addresses they link to outside it. Kept free of Next.js and React so node --test
// runs it as it is.

/** The repository: the code, its issues and its pull requests. */
export const repoUrl = "https://github.com/flagon-io/harbinger";

/** Flagon, Inc., who builds and owns Harbinger. */
export const flagonUrl = "https://www.flagon.io";

/** The license every line of the repository is under. */
export const licenseUrl = `${repoUrl}/blob/main/LICENSE`;

/** How the name and the mark may be used. */
export const trademarksUrl = `${repoUrl}/blob/main/TRADEMARKS.md`;

/** Where to report a vulnerability privately: the repository's private vulnerability reporting. */
export const reportVulnerabilityUrl = `${repoUrl}/security/advisories/new`;

/**
 * The community's Discord, where support happens: the people who build Harbinger are in it, and so are the people
 * using it.
 */
export const discordUrl = "https://discord.gg/dtYQs6rPXN";

/** Where a bug or a request goes. */
export const issuesUrl = `${repoUrl}/issues`;

/** What the header links to before the docs, which are on a site of their own. */
export const mainLinks = [
  { label: "Product", href: "/platform" },
  { label: "Pricing", href: "/pricing" },
] as const;

/**
 * Every public page, in the order the sitemap lists them: what the site says about Harbinger, then signing up and
 * in, then the fine print. Before launch only / is open (comingSoonRedirect sends the rest there), and the sitemap
 * lists only it.
 */
export const publicPaths = [
  "/",
  "/platform",
  "/cloud",
  "/pricing",
  "/open-source",
  "/about",
  "/changelog",
  "/contact",
  "/signup",
  "/login",
  "/privacy",
  "/security",
  "/terms",
] as const;
