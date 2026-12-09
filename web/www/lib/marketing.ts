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

/** A place Harbinger is, or will be, off the site, shown as its logo under the footer's lockup. */
export type SocialLink = {
  /** Which network: its logo is web/ui's lib/social-icons'. */
  network:
    | "discord"
    | "github"
    | "reddit"
    | "x"
    | "bluesky"
    | "threads"
    | "mastodon"
    | "linkedin"
    | "youtube"
    | "twitch"
    | "tiktok"
    | "instagram"
    | "facebook";
  /** The network's name, for the accessible name: "Harbinger on Discord". */
  label: string;
  /** Whose account it is, when it isn't Harbinger's own: LinkedIn is Flagon's company page. */
  owner?: string;
  /** Where it goes: none until the account is there. */
  href?: string;
  /**
   * Whether it's a link. One that isn't shows its logo dimmed, as coming soon, and isn't focusable or clickable; one
   * without a logo shows nothing.
   */
  enabled: boolean;
};

/** Flagon, Inc.'s company page, which flagon.io links to and which links back to it. */
export const linkedinUrl = "https://www.linkedin.com/company/flagon-io";

/**
 * Harbinger's social links, in the footer's order: where the community talks and the code is, then the networks of
 * short posts, the professional one, video, and photos. The community chat and LinkedIn, Flagon's company page, are
 * on. The repository is public, but stays off until it's agreed it should sit beside the chat; the others wait for
 * their accounts.
 */
export const socialLinks: readonly SocialLink[] = [
  { network: "discord", label: "Discord", href: discordUrl, enabled: true },
  { network: "github", label: "GitHub", enabled: false },
  { network: "reddit", label: "Reddit", enabled: false },
  { network: "x", label: "X", enabled: false },
  { network: "bluesky", label: "Bluesky", enabled: false },
  { network: "threads", label: "Threads", enabled: false },
  { network: "mastodon", label: "Mastodon", enabled: false },
  { network: "linkedin", label: "LinkedIn", owner: "Flagon", href: linkedinUrl, enabled: true },
  { network: "youtube", label: "YouTube", enabled: false },
  { network: "twitch", label: "Twitch", enabled: false },
  { network: "tiktok", label: "TikTok", enabled: false },
  { network: "instagram", label: "Instagram", enabled: false },
  { network: "facebook", label: "Facebook", enabled: false },
];

// The addresses people write to, one for each kind of question, so each reaches the people who answer it. Mail we send
// comes from elsewhere (MAIL_FROM); these are only for writing to us.

/** Anything that has no address of its own. */
export const contactEmail = "hey@useharbinger.com";
/** Questions about the data we hold, and requests about it. */
export const privacyEmail = "privacy@useharbinger.com";
/** The terms, and legal notices. */
export const legalEmail = "legal@useharbinger.com";
/** A vulnerability, from someone without a GitHub account: private vulnerability reporting comes first. */
export const securityEmail = "security@useharbinger.com";

/** Where a bug or a request goes. */
export const issuesUrl = `${repoUrl}/issues`;

/** What the header links to before the docs, which are on a site of their own. */
export const mainLinks = [
  { label: "Product", href: "/platform" },
  { label: "Pricing", href: "/pricing" },
] as const;

/**
 * Every page of www's, in the order the sitemap lists them: what the site says about Harbinger, then the fine print.
 * Signing up and in are the app's (web/app). Before launch only / is open (comingSoonRedirect sends the rest there),
 * and the sitemap lists only it.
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
  "/privacy",
  "/security",
  "/terms",
] as const;
