// The site's sections: each a root folder, with its own sidebar, and a tab in the header. The public ones are in
// content/docs and read from the left; the team's (Product, Engineering, Design, Design system) are set apart at the
// right, and exist everywhere but production (lib/team.ts). Product, Engineering and Design are folders of the
// repository's docs/ (lib/repo-docs.ts); the design system's pages are the site's own, beside the code they describe.
export interface Section {
  title: string;
  /** its folder's URL: every page in the section is under it */
  url: string;
  /** one line on what it covers, on the home page */
  description: string;
  /** the team's own: never shown in production */
  team?: boolean;
}

export const sections: readonly Section[] = [
  { title: "Get started", url: "/get-started", description: "What Harbinger is, and where to begin." },
  { title: "Platform", url: "/platform", description: "The core every module builds on." },
  { title: "API", url: "/api", description: "Everything Harbinger does, over HTTPS." },
  { title: "Brand", url: "/brand", description: "The mark, its lockups, and how to use them." },
  { title: "Product", url: "/product", description: "What we're building, and for whom.", team: true },
  { title: "Engineering", url: "/engineering", description: "How it's built, and why.", team: true },
  { title: "Design", url: "/design", description: "How the product looks and works for its people.", team: true },
  { title: "Design system", url: "/design-system", description: "The components, and their baselines.", team: true },
];

/** The section a URL is in, if any. */
export function sectionOf(url: string): Section | undefined {
  return sections.find((s) => url === s.url || url.startsWith(`${s.url}/`));
}

/** Whether a URL is in one of the team's sections. */
export function isTeamUrl(url: string): boolean {
  return sectionOf(url)?.team === true;
}
