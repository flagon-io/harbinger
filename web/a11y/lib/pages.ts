// Every page the scan visits (scan.spec.ts), and how. www's and the app's routes each have their say here, by the
// pattern Next.js gives them (routes.ts): one or more visits, or why there's none. The docs' are their home, the API
// reference, and every page of theirs: the site's own, from its meta.json files, the design system's gallery among
// them, and the team's, from docs/. pages.test.ts fails when a route has no say, or a say has no route, so a new
// page is either scanned or excused, never forgotten. The operators' console's are its sign-in page and the page its
// gate shows anyone outside it.
import { docsPages, repoDocs } from "./routes.ts";

export type App = "www" | "app" | "docs" | "sudo";

/**
 * Who's looking: someone signed out; a seeded workspace owner, the member; the seeded account new to Harbinger, whom
 * the member invites, the invitee; the seeded owner of a developer's workspace, which made an app, the developer; or
 * the seeded account in two workspaces, several. Each signs in through the sign-in form (auth.setup.ts).
 */
export type Visitor = "visitor" | "member" | "invitee" | "developer" | "several";

export type Page = {
  app: App;
  /** The route's pattern, as routes.ts reads it: what the allowlist and the titles' uniqueness go by. */
  route: string;
  /** Where to go. A pattern's [param] is found on `from`, from the first link there that matches it. */
  path: string;
  as: Visitor;
  /** A page whose route has more than one state worth seeing: what this one is. */
  state?: string;
  /**
   * For a path with a [param]: the page that links to one, or "invitation", the one the member sends at sign-in. A page
   * under one ([contactId]/edit) is found by the link to the one it's under.
   */
  from?: string;
  /**
   * Where on `from` to look for the link, when a link elsewhere on it (the sidebar's) matches the pattern too: a CSS
   * selector, the page's main content ("main") most often.
   */
  within?: string;
  /** The page's h1, when it says which state it is: a visit that lands elsewhere fails rather than scanning it. */
  heading?: RegExp;
  /** A button to press once the page is in, whose dialog is then scanned with the page under it. */
  open?: string;
  /** The status it answers with, when it isn't a success: a 404's. */
  status?: number;
  /** Served by the console behind a gate that refuses this machine (servers.ts), not the open one. */
  gated?: true;
  /**
   * Drawn without the app: no React and no theme, so there's nothing to wait for and no dark scheme to switch to. It's
   * scanned as the browser draws it, light.
   */
  plain?: true;
};

/** The seeded workspace the member owns (internal/seed). */
export const workspace = "northwind-supply";

/** The seeded workspace the developer owns, which made the seeded app Form Relay (internal/seed). */
export const developerWorkspace = "kestrel-labs";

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
  // Signed in on the app too, whose hint makes the header's button Open app.
  "/pricing": [
    { path: "/pricing", as: "visitor" },
    { path: "/pricing", as: "member", state: "signed in" },
  ],
  "/privacy": visit("/privacy"),
  "/security": visit("/security"),
  "/terms": visit("/terms"),
};

/** The app's routes, the signed-in product's, signing in and up among them: each with its visits, or why it has none. */
export const productRoutes: Record<string, Say> = {
  "/login": visit("/login"),
  "/signup": visit("/signup"),
  "/sso": visit("/sso"),
  // Its error states: a link that isn't a request, and a request from an app Harbinger doesn't know; and consent, for
  // the seeded app Daily Digest (internal/seed), by its client ID and redirect URI.
  "/oauth/authorize": [
    { path: "/oauth/authorize", as: "visitor", state: "unreadable link", heading: /isn't a valid request/ },
    {
      path: "/oauth/authorize?response_type=code&client_id=no-such-app&redirect_uri=https%3A%2F%2Fapp.example.test%2Fcallback&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256",
      as: "member",
      state: "unknown app",
      heading: /can't connect this app/,
    },
    {
      path: "/oauth/authorize?response_type=code&client_id=client_01kc000qqde0080000000000g2&redirect_uri=https%3A%2F%2Fdaily-digest.harbinger.test%2Foauth%2Fcallback&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256",
      as: "member",
      state: "consent",
      heading: /^Allow Daily Digest to use your account\?$/,
    },
  ],
  // An invitation's page, from its email's link: signed out, it asks who you are; signed in as the one invited, it's
  // the invitation, to accept or decline; as anyone else, it isn't there.
  "/invitations/[invitationId]": [
    {
      path: "/invitations/[invitationId]",
      as: "visitor",
      state: "signed out",
      from: "invitation",
      heading: /You've been invited/,
    },
    { path: "/invitations/[invitationId]", as: "invitee", state: "for you", from: "invitation", heading: /^Join / },
    {
      path: "/invitations/[invitationId]",
      as: "member",
      state: "for someone else",
      from: "invitation",
      heading: /isn't here/,
    },
    // A link that isn't an invitation's, signed out: the 404 in the account pages' look; signed in, in your
    // account's frame.
    {
      path: "/invitations/not-an-invitation",
      as: "visitor",
      state: "not an invitation",
      heading: /^This page isn't here$/,
    },
    {
      path: "/invitations/not-an-invitation",
      as: "member",
      state: "not an invitation, signed in",
      heading: /^This page isn't here$/,
    },
  ],
  // Another workspace, for the member; the first, for the invitee, who's in none and has the member's invitation.
  // Billing is on in this run (playwright.config.ts), so both choose a plan.
  "/new": [
    { path: "/new", as: "member", heading: /^Make a workspace$/ },
    { path: "/new", as: "invitee", state: "the first, invited", heading: /^Make your first workspace$/ },
  ],
  // Choosing a workspace, where someone in several lands as they sign in.
  "/workspaces": visit("/workspaces", "several", { heading: /^Choose a workspace$/ }),
  // The step after making a workspace, for its owner: Ask's interview, and the same questions as a form.
  "/new/[workspace]": [
    { path: `/new/${workspace}`, as: "member", heading: /^What will you use Harbinger for\?$/ },
    {
      path: `/new/${workspace}?form`,
      as: "member",
      state: "as a form",
      heading: /^What will you use Harbinger for\?$/,
    },
  ],
  // A workspace's home, its overview: the command palette's field and its columns; with the palette open over it, and
  // with Ask's panel open over it; and a workspace its visitor isn't in: the app's 404, answered with a 404, with their
  // account's way on.
  "/[workspace]": [
    { path: `/${workspace}`, as: "member", heading: /^Welcome to / },
    { path: `/${workspace}`, as: "member", state: "searching", open: "Search" },
    { path: `/${workspace}`, as: "member", state: "asking", open: "Ask" },
    {
      path: "/no-such-workspace",
      as: "member",
      state: "not yours",
      status: 404,
      heading: /^This page isn't here$/,
    },
  ],
  // An address under the workspace that matches no page: its 404, inside its sidebar.
  "/[workspace]/[...missing]": visit(`/${workspace}/no-such-page`, "member", { heading: /^This page isn't here$/ }),
  "/[workspace]/settings/profile": visit(`/${workspace}/settings/profile`, "member"),
  // Its AI, for its owner, the member: the assistant's switch, and the models with the owners' choice of them.
  "/[workspace]/settings/ai": visit(`/${workspace}/settings/ai`, "member"),
  // Its plan and its card, for its owner, the member: billing is on in this run.
  "/[workspace]/settings/billing": visit(`/${workspace}/settings/billing`, "member"),
  // The apps members have let into it, for its owner, the member: none, as nothing seeds a grant.
  "/[workspace]/settings/installations": visit(`/${workspace}/settings/installations`, "member"),
  // The apps installed on it, and what's waiting: the seeded Form Relay, and a member's request for Daily Digest.
  "/[workspace]/settings/installed-apps": visit(`/${workspace}/settings/installed-apps`, "member"),
  // The apps it has registered, for its owner, the member: none, and registering one.
  "/[workspace]/settings/apps": visit(`/${workspace}/settings/apps`, "member"),
  "/[workspace]/settings/apps/new": visit(`/${workspace}/settings/apps/new`, "member"),
  // An app it has registered, for the developer: the seeded Form Relay, from their workspace's list.
  "/[workspace]/settings/apps/[appId]": visit(`/${developerWorkspace}/settings/apps/[appId]`, "developer", {
    from: `/${developerWorkspace}/settings/apps`,
  }),
  // The workspace's tokens, for its owner, the member; one of them, made through the form as they sign in
  // (auth.setup.ts): nothing seeds one.
  "/[workspace]/settings/access-tokens": visit(`/${workspace}/settings/access-tokens`, "member"),
  "/[workspace]/settings/access-tokens/new": visit(`/${workspace}/settings/access-tokens/new`, "member"),
  "/[workspace]/settings/access-tokens/[accessTokenId]": visit(
    `/${workspace}/settings/access-tokens/[accessTokenId]`,
    "member",
    { from: `/${workspace}/settings/access-tokens` },
  ),
  // Its MCP server and how to connect a client, and the agents members connected, for its owner, the member: none, as
  // nothing seeds a grant.
  "/[workspace]/settings/agents": visit(`/${workspace}/settings/agents`, "member"),
  // Its maximum token lifetime, for its owner, the member: none set, the form to set one.
  "/[workspace]/settings/token-lifetime": visit(`/${workspace}/settings/token-lifetime`, "member"),
  // Its roles, for its owner, the member: the built-in ones, as nothing seeds one of its own; making one; and the
  // first listed, the owner's, which never changes, shown as it is.
  "/[workspace]/settings/roles": visit(`/${workspace}/settings/roles`, "member"),
  "/[workspace]/settings/roles/new": visit(`/${workspace}/settings/roles/new`, "member"),
  "/[workspace]/settings/roles/[roleId]": visit(`/${workspace}/settings/roles/[roleId]`, "member", {
    from: `/${workspace}/settings/roles`,
    within: "main",
  }),
  // The marketplace, for its owner, the member: its home's curated sections, a category's listings, a search's
  // results, and a search that finds nothing.
  "/[workspace]/apps": [
    { path: `/${workspace}/apps`, as: "member", heading: /^Apps$/ },
    { path: `/${workspace}/apps?category=sales`, as: "member", state: "a category", heading: /^Sales$/ },
    { path: `/${workspace}/apps?q=pipe`, as: "member", state: "a search", heading: /^Apps$/ },
    { path: `/${workspace}/apps?q=zzzz`, as: "member", state: "a search with no results", heading: /^Apps$/ },
  ],
  // An app's install screen.
  "/[workspace]/apps/[appSlug]": visit(`/${workspace}/apps/quotes`, "member"),
  // The workspace's dashboards, its default made as it's first read, with the New dashboard dialog open over them; its
  // reports, and the first of them the list links to, its chart, table and filters.
  "/[workspace]/dashboards": [
    { path: `/${workspace}/dashboards`, as: "member" },
    { path: `/${workspace}/dashboards`, as: "member", state: "making a dashboard", open: "New dashboard" },
  ],
  "/[workspace]/reports": visit(`/${workspace}/reports`, "member"),
  "/[workspace]/reports/[reportKey]": visit(`/${workspace}/reports/[reportKey]`, "member", {
    from: `/${workspace}/reports`,
  }),
  // The agreement the member makes as they sign in (auth.setup.ts), and its form: nothing seeds one. My day, Field
  // service's, which the member installs as they sign in, in a zone of its own (?tz=), as the browser would give it,
  // so the page isn't sent on to ask for one while it's scanned.
  "/[workspace]/agreements": visit(`/${workspace}/agreements`, "member"),
  "/[workspace]/agreements/new": visit(`/${workspace}/agreements/new`, "member"),
  "/[workspace]/agreements/[agreementId]": visit(`/${workspace}/agreements/[agreementId]`, "member", {
    from: `/${workspace}/agreements`,
  }),
  "/[workspace]/agreements/[agreementId]/edit": visit(`/${workspace}/agreements/[agreementId]/edit`, "member", {
    from: `/${workspace}/agreements`,
  }),
  "/[workspace]/my-day": visit(`/${workspace}/my-day?tz=UTC`, "member", { heading: /^My day$/ }),
  // The record the member makes through the API as they sign in (auth.setup.ts), with the Download report dialog open
  // over the list; and the record's page, with the form correcting it open over it: nothing seeds one.
  "/[workspace]/application-records": [
    { path: `/${workspace}/application-records`, as: "member" },
    { path: `/${workspace}/application-records`, as: "member", state: "downloading a report", open: "Download report" },
  ],
  "/[workspace]/application-records/[recordId]": [
    { path: `/${workspace}/application-records/[recordId]`, as: "member", from: `/${workspace}/application-records` },
    {
      path: `/${workspace}/application-records/[recordId]`,
      as: "member",
      state: "correcting it",
      from: `/${workspace}/application-records`,
      open: "Correct",
    },
  ],
  // The member's tasks and mentions in a zone of its own (?tz=), as My day: none yet, as nothing seeds one.
  "/[workspace]/tasks": visit(`/${workspace}/tasks?tz=UTC`, "member", { heading: /^My tasks$/ }),
  // The organization, its customer, the pipeline and the deal the member makes as they sign in (auth.setup.ts):
  // nothing seeds them.
  "/[workspace]/contacts": visit(`/${workspace}/contacts`, "member"),
  "/[workspace]/contacts/new": visit(`/${workspace}/contacts/new`, "member"),
  "/[workspace]/contacts/[contactId]": visit(`/${workspace}/contacts/[contactId]`, "member", {
    from: `/${workspace}/contacts`,
  }),
  "/[workspace]/contacts/[contactId]/edit": visit(`/${workspace}/contacts/[contactId]/edit`, "member", {
    from: `/${workspace}/contacts`,
  }),
  "/[workspace]/customers": visit(`/${workspace}/customers`, "member"),
  "/[workspace]/customers/new": visit(`/${workspace}/customers/new`, "member"),
  // With no files yet; and with the dialog to add a place open over it.
  "/[workspace]/customers/[customerId]": [
    { path: `/${workspace}/customers/[customerId]`, as: "member", from: `/${workspace}/customers` },
    {
      path: `/${workspace}/customers/[customerId]`,
      as: "member",
      state: "adding a place",
      from: `/${workspace}/customers`,
      open: "Add a place",
    },
  ],
  "/[workspace]/customers/[customerId]/edit": visit(`/${workspace}/customers/[customerId]/edit`, "member", {
    from: `/${workspace}/customers`,
  }),
  // A customer's billing: their balance, no payment methods (no provider is connected in this run), autopay and
  // their invoices.
  "/[workspace]/customers/[customerId]/billing": visit(`/${workspace}/customers/[customerId]/billing`, "member", {
    from: `/${workspace}/customers`,
  }),
  // The invoices, with the draft the member makes as they sign in (auth.setup.ts), and with the Bill completed work
  // dialog open over them; the form for a new one; and the draft's own page.
  "/[workspace]/invoices": [
    { path: `/${workspace}/invoices`, as: "member" },
    { path: `/${workspace}/invoices`, as: "member", state: "billing completed work", open: "Bill completed work" },
  ],
  "/[workspace]/invoices/new": visit(`/${workspace}/invoices/new`, "member"),
  "/[workspace]/invoices/[invoiceId]": visit(`/${workspace}/invoices/[invoiceId]`, "member", {
    from: `/${workspace}/invoices`,
  }),
  "/[workspace]/sales": visit(`/${workspace}/sales`, "member"),
  "/[workspace]/sales/deals": visit(`/${workspace}/sales/deals`, "member"),
  "/[workspace]/sales/deals/new": visit(`/${workspace}/sales/deals/new`, "member"),
  "/[workspace]/sales/deals/[dealId]": visit(`/${workspace}/sales/deals/[dealId]`, "member", {
    from: `/${workspace}/sales/deals`,
  }),
  "/[workspace]/sales/deals/[dealId]/edit": visit(`/${workspace}/sales/deals/[dealId]/edit`, "member", {
    from: `/${workspace}/sales/deals`,
  }),
  "/[workspace]/members": visit(`/${workspace}/members`, "member"),
  "/[workspace]/members/invitations": visit(`/${workspace}/members/invitations`, "member"),
  // What a member may do and from where, for its owner, the member, who may manage roles: the first in the list,
  // themselves, linked from the list's rows (the sidebar's Invitations would match too).
  "/[workspace]/members/[member]": visit(`/${workspace}/members/[member]`, "member", {
    from: `/${workspace}/members`,
    within: "main",
  }),
  // For its owner, the member: none added yet, and with the dialog to add one open over it.
  "/[workspace]/settings/domains": [
    { path: `/${workspace}/settings/domains`, as: "member" },
    {
      path: `/${workspace}/settings/domains`,
      as: "member",
      state: "adding a domain",
      open: "Add a domain",
    },
  ],
  "/[workspace]/settings/security": visit(`/${workspace}/settings/security`, "member"),
  // Its payment provider, for its owner, the member: none connected in this run, so the form to connect one.
  "/[workspace]/settings/payments": visit(`/${workspace}/settings/payments`, "member"),
  // Its invoicing terms and tax rates, for its owner, the member: none yet, and with the dialog to add one open.
  "/[workspace]/settings/invoicing": [
    { path: `/${workspace}/settings/invoicing`, as: "member" },
    { path: `/${workspace}/settings/invoicing`, as: "member", state: "adding a tax rate", open: "Add a tax rate" },
  ],
  // Directory sync, for its owner, the member: its endpoint, no tokens yet, the test and no requests.
  "/[workspace]/settings/directory-sync": visit(`/${workspace}/settings/directory-sync`, "member"),
  // For its owner, the member: its apps' objects, and with the New object dialog open over it.
  "/[workspace]/objects": [
    { path: `/${workspace}/objects`, as: "member" },
    { path: `/${workspace}/objects`, as: "member", state: "making an object", open: "New object" },
  ],
  // Its workflows and their runs, for its owner, the member: none yet. And the form to make one.
  "/[workspace]/workflows": visit(`/${workspace}/workflows`, "member"),
  "/[workspace]/workflows/new": visit(`/${workspace}/workflows/new`, "member"),
  "/[workspace]/workflows/runs/[runId]": {
    skip: "needs a workflow's run, which nothing seeds: a run starts only from an event the workflow follows",
  },
  // The first object listed: an app's, with its fields.
  "/[workspace]/objects/[object]": visit(`/${workspace}/objects/[object]`, "member", { from: `/${workspace}/objects` }),
  // And with the New team dialog open over it.
  "/[workspace]/teams": [
    { path: `/${workspace}/teams`, as: "member" },
    { path: `/${workspace}/teams`, as: "member", state: "making a team", open: "New team" },
  ],
  // The team the member makes as they sign in (auth.setup.ts): nothing seeds one.
  "/[workspace]/teams/[team]": visit(`/${workspace}/teams/[team]`, "member", { from: `/${workspace}/teams` }),
  // What that team grants, for its owner, the member, who may manage teams: the editor, nothing granted yet.
  "/[workspace]/teams/[team]/permissions": visit(`/${workspace}/teams/[team]/permissions`, "member", {
    from: `/${workspace}/teams`,
  }),
  // And with the New item dialog open over it.
  "/[workspace]/catalog": [
    { path: `/${workspace}/catalog`, as: "member" },
    { path: `/${workspace}/catalog`, as: "member", state: "adding an item", open: "New item" },
  ],
  // The item the member adds as they sign in (auth.setup.ts): nothing seeds one.
  "/[workspace]/catalog/[item]": visit(`/${workspace}/catalog/[item]`, "member", { from: `/${workspace}/catalog` }),
  // Today's board, with the resource and the booking the member makes as they sign in (auth.setup.ts), and with the
  // Book time dialog open over it.
  "/[workspace]/schedule": [
    { path: `/${workspace}/schedule`, as: "member" },
    { path: `/${workspace}/schedule`, as: "member", state: "booking time", open: "Book time" },
  ],
  // And with the Add resource dialog open over it.
  "/[workspace]/schedule/resources": [
    { path: `/${workspace}/schedule/resources`, as: "member" },
    { path: `/${workspace}/schedule/resources`, as: "member", state: "adding a resource", open: "Add resource" },
  ],
  // The resource the member adds as they sign in (auth.setup.ts): nothing seeds one.
  "/[workspace]/schedule/resources/[resource]": visit(`/${workspace}/schedule/resources/[resource]`, "member", {
    from: `/${workspace}/schedule/resources`,
  }),
  // The jobs, with the job the member adds as they sign in (auth.setup.ts), and with the New job dialog open over them.
  "/[workspace]/jobs": [
    { path: `/${workspace}/jobs`, as: "member" },
    { path: `/${workspace}/jobs`, as: "member", state: "adding a job", open: "New job" },
  ],
  // The job the member adds as they sign in (auth.setup.ts), with the photo started on it in its files: nothing seeds
  // one.
  "/[workspace]/jobs/[jobId]": visit(`/${workspace}/jobs/[jobId]`, "member", { from: `/${workspace}/jobs` }),
  // Today's dispatch board, with the member's resource and their job waiting for a visit beside it.
  "/[workspace]/dispatch": visit(`/${workspace}/dispatch`, "member"),
  // The territory the member adds as they sign in (auth.setup.ts), in the list and on its map, and on its own page.
  "/[workspace]/territories": visit(`/${workspace}/territories`, "member"),
  "/[workspace]/territories/new": visit(`/${workspace}/territories/new`, "member"),
  "/[workspace]/territories/[territoryId]": visit(`/${workspace}/territories/[territoryId]`, "member", {
    from: `/${workspace}/territories`,
  }),
  // Today's plans in UTC, with the preview the member makes as they sign in, and that plan's own page.
  "/[workspace]/route-plans": visit(`/${workspace}/route-plans?tz=UTC`, "member", { heading: /^Route plans$/ }),
  "/[workspace]/route-plans/[routePlanId]": visit(`/${workspace}/route-plans/[routePlanId]`, "member", {
    from: `/${workspace}/route-plans?tz=UTC`,
  }),
  // The quotes, with the draft the member makes as they sign in (auth.setup.ts), once they've installed Quotes; its
  // form; and the draft's page, its form and its printable copy.
  "/[workspace]/quotes": visit(`/${workspace}/quotes`, "member"),
  "/[workspace]/quotes/new": visit(`/${workspace}/quotes/new`, "member"),
  "/[workspace]/quotes/[quoteId]": visit(`/${workspace}/quotes/[quoteId]`, "member", { from: `/${workspace}/quotes` }),
  "/[workspace]/quotes/[quoteId]/edit": visit(`/${workspace}/quotes/[quoteId]/edit`, "member", {
    from: `/${workspace}/quotes`,
  }),
  "/[workspace]/quotes/[quoteId]/print": visit(`/${workspace}/quotes/[quoteId]/print`, "member", {
    from: `/${workspace}/quotes`,
  }),
  "/quote/[token]": {
    skip: "needs a quote's link, which the API shows once, as it's sent, and nothing seeds in the member's workspace",
  },
  // For its owner, the member, whose invitation at sign-in (auth.setup.ts) is in it.
  "/[workspace]/settings/security-log": visit(`/${workspace}/settings/security-log`, "member"),
  // Its exports and imports, for its owner, the member: none yet, so the button to export and the archive chooser.
  "/[workspace]/settings/export": visit(`/${workspace}/settings/export`, "member"),
  "/[workspace]/settings/webhooks": visit(`/${workspace}/settings/webhooks`, "member"),
  // Its messaging, for its owner, the member: the sending settings, and no senders or templates yet; and with the
  // dialogs to add a sender and a template open over it.
  "/[workspace]/settings/messaging": [
    { path: `/${workspace}/settings/messaging`, as: "member" },
    { path: `/${workspace}/settings/messaging`, as: "member", state: "adding a sender", open: "Add sender" },
    { path: `/${workspace}/settings/messaging`, as: "member", state: "adding a template", open: "Add template" },
  ],
  // The workspace's integrations, for its owner, the member: none connected, the contacts connectors to connect.
  "/[workspace]/settings/integrations": visit(`/${workspace}/settings/integrations`, "member"),
  "/[workspace]/settings/webhooks/new": visit(`/${workspace}/settings/webhooks/new`, "member"),
  "/[workspace]/settings/webhooks/[webhookId]": {
    skip: "needs a webhook, which nothing seeds: adding one would send a ping out of the run to a real address",
  },
  // An install link to a seeded app, Daily Digest, to choose where; and to no app the member can see: the page says
  // so, in their account's frame.
  "/apps/[appSlug]/install": [
    { path: "/apps/daily-digest/install", as: "member", heading: /^Install Daily Digest$/ },
    { path: "/apps/no-such-app/install", as: "member", state: "no such app", heading: /^This app isn't here$/ },
  ],
  "/settings/account": visit("/settings/account", "member"),
  "/settings/profile": visit("/settings/profile", "member"),
  "/settings/appearance": visit("/settings/appearance", "member"),
  // The member's authorized apps: none, as nothing seeds a grant.
  "/settings/applications": visit("/settings/applications", "member"),
  // The member's connected accounts in each workspace, none linked: every connector to link, the test ones labeled.
  "/settings/connected-accounts": visit("/settings/connected-accounts", "member"),
  "/settings/applications/[authorizedAppId]": {
    skip: "an app's page needs a grant, which only approving consent makes, and the scan approves nothing",
  },
  // And with a dialog open over it.
  "/settings/emails": [
    { path: "/settings/emails", as: "member" },
    { path: "/settings/emails", as: "member", state: "adding an address", open: "Add an address" },
  ],
  "/settings/notifications": visit("/settings/notifications", "member"),
  "/settings/security": visit("/settings/security", "member"),
  "/settings/security-log": visit("/settings/security-log", "member"),
  "/settings/sessions": visit("/settings/sessions", "member"),
  "/settings/sessions/[sessionId]": visit("/settings/sessions/[sessionId]", "member", { from: "/settings/sessions" }),
  "/settings/tokens": visit("/settings/tokens", "member"),
  "/settings/tokens/new": visit("/settings/tokens/new", "member"),
  // The member's token, made through the form as they sign in (auth.setup.ts): nothing seeds one.
  "/settings/tokens/[tokenId]": visit("/settings/tokens/[tokenId]", "member", { from: "/settings/tokens" }),
  // And for the invitee, in none: the invitation waiting for them, over the empty list.
  "/settings/workspaces": [
    { path: "/settings/workspaces", as: "member" },
    { path: "/settings/workspaces", as: "invitee", state: "in none, invited" },
  ],
  // An address under your settings that matches no page: their 404, inside their sidebar.
  "/settings/[...missing]": visit("/settings/no-such-page", "member", { heading: /^This page isn't here$/ }),
};

/**
 * The 404s no route names: an address that matches no page at all. www's is the one it has (any other path is the
 * app's), in the site's header and footer, answered with a 404.
 */
export const notFoundPages: Page[] = [
  {
    app: "www",
    route: "404",
    path: "/pricing/no-such-page",
    as: "visitor",
    state: "an address under a page",
    status: 404,
    heading: /^This page isn't here\.$/,
  },
];

// The console's pages past sign-in need an operator signed in, and signing in is a passkey: WebAuthn refuses an IP
// address as the passkey's domain, and every server here is on 127.0.0.1, so no passkey can be made or used. They're
// scanned where an operator can sign in, by hand, until the scan runs on a name a passkey takes.
const operatorOnly = {
  skip: "an operator's page, past a passkey sign-in, which WebAuthn refuses on 127.0.0.1 (see operatorOnly)",
};

/** The operators' console's routes: its sign-in page, and why the rest aren't scanned. */
export const sudoRoutes: Record<string, Say> = {
  "/": operatorOnly,
  "/ai-costs": operatorOnly,
  "/operator-log": operatorOnly,
  "/people/[userId]": operatorOnly,
  "/sign-in": visit("/sign-in", "visitor", { heading: /^Sign in to the console$/ }),
  "/workspaces/[workspaceId]": operatorOnly,
};

/** The page the console's gate shows anyone outside it, whatever they asked for: plain, and a 403. */
export const gatePages: Page[] = [
  {
    app: "sudo",
    route: "/",
    path: "/",
    as: "visitor",
    state: "outside the gate",
    status: 403,
    gated: true,
    plain: true,
    heading: /^This console isn't open to you here$/,
  },
];

/** The docs' routes: each is scanned through the pages below, or says why not. */
export const docsRoutes: Record<string, Say> = {
  // And with search open, as every page has it.
  "/": [
    { path: "/", as: "visitor" },
    { path: "/", as: "visitor", state: "searching", open: "Search the docs…" },
  ],
  "/[...slug]": { skip: "every page it serves is visited one by one: the site's own and the team's (docsSitePages)" },
  "/api/reference": visit("/api/reference"),
  "/api/reference/[group]": visit("/api/reference/[group]", "visitor", { from: "/api/reference" }),
};

/** The design system's gallery: every component's page, in the sidebar's order, and the one page every email is on. */
export const gallery = [...docsPages("/design-system/components"), "/design-system/emails"];

/**
 * Every page the docs' [...slug] serves: the site's own, in the sidebar's order (the gallery's among them), then the
 * team's docs from the repository's docs/ folder.
 */
export const docsSitePages = [...docsPages(""), ...repoDocs()];

/** Every visit the scan makes. */
export function pages(): Page[] {
  const out: Page[] = [];
  for (const [app, routes] of [
    ["www", wwwRoutes],
    ["app", productRoutes],
    ["docs", docsRoutes],
    ["sudo", sudoRoutes],
  ] as const) {
    for (const [route, say] of Object.entries(routes)) {
      if (!Array.isArray(say)) continue;
      for (const v of say) out.push({ app, route, ...v });
    }
  }
  for (const path of docsSitePages) {
    out.push({ app: "docs", route: path, path, as: "visitor" });
  }
  out.push(...notFoundPages, ...gatePages);
  return out;
}

/** A page's name in the report and the allowlist: its app and route, and its state if its route has several. */
export function pageName(page: Pick<Page, "app" | "route" | "state">): string {
  return `${page.app} ${page.route}${page.state ? ` (${page.state})` : ""}`;
}
