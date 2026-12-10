// Where the scan finds the apps: the API, www, the app and the docs, each on a port of its own, away from `make dev`'s
// (8080, 3000, 3002 and 3001), so both can run at once. A11Y_API_PORT, A11Y_WWW_PORT, A11Y_APP_PORT and
// A11Y_DOCS_PORT move them. The docs run a second time as production would (A11Y_DOCS_PRODUCTION_PORT), for what
// production alone hides: the team's pages.
import { join } from "node:path";

import type { App } from "./pages.ts";

const port = (name: string, fallback: number) => Number(process.env[name] || fallback);

export const ports = {
  api: port("A11Y_API_PORT", 18780),
  www: port("A11Y_WWW_PORT", 13780),
  app: port("A11Y_APP_PORT", 13783),
  docs: port("A11Y_DOCS_PORT", 13781),
  docsProduction: port("A11Y_DOCS_PRODUCTION_PORT", 13782),
};

/** The docs as production serves them: APP_ENV=production, open (not coming soon). */
export const docsProductionOrigin = `http://127.0.0.1:${ports.docsProduction}`;

/**
 * Each app's origin, on 127.0.0.1: a secure context, as localhost is, so the session's __Host- cookie is kept. A cookie
 * ignores the port, so www, the app and the docs share the theme's here, as an environment's sites do under its domain.
 */
export const origins: Record<App | "api", string> = {
  api: `http://127.0.0.1:${ports.api}`,
  www: `http://127.0.0.1:${ports.www}`,
  app: `http://127.0.0.1:${ports.app}`,
  docs: `http://127.0.0.1:${ports.docs}`,
};

const auth = join(import.meta.dirname, "..", ".auth");

/** Where the signed-in member's session is kept between the sign-in (auth.setup.ts) and the pages that use it. */
export const memberState = join(auth, "member.json");

/** The invitee's session, kept the same way. */
export const inviteeState = join(auth, "invitee.json");

/** The developer's session, kept the same way. */
export const developerState = join(auth, "developer.json");

/** The invitation the member sends the invitee as they sign in (auth.setup.ts): its ID, for its page. */
export const invitationFile = join(auth, "invitation.json");
