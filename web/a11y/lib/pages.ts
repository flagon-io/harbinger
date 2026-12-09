// Every page the scan visits (scan.spec.ts), and how. www's routes each have their say here, by the pattern Next.js
// gives them (routes.ts): one or more visits, or why there's none. The docs' are their home, a page of prose, and the
// whole design system's gallery, components and emails, from its meta.json files. pages.test.ts fails when a route has
// no say, or a say has no route, so a new page is either scanned or excused, never forgotten.
import { docsPages } from "./routes.ts";

export type App = "www" | "docs";

/** Who's looking: someone signed out, or a seeded workspace owner, signed in through the sign-in form (auth.setup.ts). */
export type Visitor = "visitor" | "member";

export type Page = {
  app: App;
  /** The route's pattern, as routes.ts reads it: what the allowlist and the titles' uniqueness go by. */
  route: string;
  /** Where to go. A pattern's [param] is found on `from`, from the first link there that matches it. */
  path: string;
  as: Visitor;
  /** A page whose route has more than one state worth seeing: what this one is. */
  state?: string;
  /** For a path with a [param]: the page that links to one. */
  from?: string;
  /** The page's h1, when it says which state it is: a visit that lands elsewhere fails rather than scanning it. */
  heading?: RegExp;
};

/** The seeded workspace the member owns (internal/seed). */
export const workspace = "northwind-supply";

type Say = Omit<Page, "app" | "route">[] | { skip: string };

const visit = (path: string, as: Visitor = "visitor", more: Partial<Page> = {}) => [{ path, as, ...more }];

/** www's routes, each with its visits, or why it has none. */
export const wwwRoutes: Record<string, Say> = {
  "/": visit("/"),
  "/about": visit("/about"),
  "/changelog": visit("/changelog"),
  "/cloud": visit("/cloud"),
  "/contact": visit("/contact"),
  "/open-source": visit("/open-source"),
  "/platform": visit("/platform"),
  // Once signed out, and once signed in: the header's account menu in place of signing in and up.
  "/pricing": [
    { path: "/pricing", as: "visitor" },
    { path: "/pricing", as: "member", state: "signed in" },
  ],
  "/privacy": visit("/privacy"),
  "/security": visit("/security"),
  "/terms": visit("/terms"),
  "/login": visit("/login"),
  "/signup": visit("/signup"),
  // Its error states: a link that isn't a request, and a request from an app Harbinger doesn't know. Consent itself
  // needs a registered app, which nothing seeds yet.
  "/oauth/authorize": [
    { path: "/oauth/authorize", as: "visitor", state: "unreadable link", heading: /isn't a valid request/ },
    {
      path: "/oauth/authorize?response_type=code&client_id=no-such-app&redirect_uri=https%3A%2F%2Fapp.example.test%2Fcallback&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256",
      as: "member",
      state: "unknown app",
      heading: /can't connect this app/,
    },
  ],
  "/new": visit("/new", "member"),
  "/[workspace]": visit(`/${workspace}`, "member"),
  "/settings": visit("/settings", "member"),
  "/settings/appearance": visit("/settings/appearance", "member"),
  "/settings/emails": visit("/settings/emails", "member"),
  "/settings/security": visit("/settings/security", "member"),
  "/settings/sessions": visit("/settings/sessions", "member"),
  "/settings/sessions/[sessionId]": visit("/settings/sessions/[sessionId]", "member", { from: "/settings/sessions" }),
  "/settings/tokens": visit("/settings/tokens", "member"),
  "/settings/tokens/new": visit("/settings/tokens/new", "member"),
  // The member's token, made through the form as they sign in (auth.setup.ts): nothing seeds one.
  "/settings/tokens/[tokenId]": visit("/settings/tokens/[tokenId]", "member", { from: "/settings/tokens" }),
  "/settings/workspaces": visit("/settings/workspaces", "member"),
};

/** The docs' routes: each is scanned through the pages below, or says why not. */
export const docsRoutes: Record<string, Say> = {
  "/": visit("/"),
  // Every page of the docs is this route: a page of prose, and the gallery's, below.
  "/[...slug]": visit("/get-started"),
  "/api/reference": visit("/api/reference"),
  "/api/reference/[group]": visit("/api/reference/[group]", "visitor", { from: "/api/reference" }),
};

/** The design system's gallery: every component's page and every email's, in the sidebar's order. */
export const gallery = [...docsPages("/design-system/components"), ...docsPages("/design-system/emails")];

/** Every visit the scan makes. */
export function pages(): Page[] {
  const out: Page[] = [];
  for (const [app, routes] of [
    ["www", wwwRoutes],
    ["docs", docsRoutes],
  ] as const) {
    for (const [route, say] of Object.entries(routes)) {
      if (!Array.isArray(say)) continue;
      for (const v of say) out.push({ app, route, ...v });
    }
  }
  for (const path of gallery) {
    out.push({ app: "docs", route: path, path, as: "visitor" });
  }
  return out;
}

/** A page's name in the report and the allowlist: its app and route, and its state if its route has several. */
export function pageName(page: Pick<Page, "app" | "route" | "state">): string {
  return `${page.app} ${page.route}${page.state ? ` (${page.state})` : ""}`;
}
