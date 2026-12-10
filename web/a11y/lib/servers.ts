// Where the scan finds the apps: the API, www, the app and the docs, each on a port of its own, away from `make dev`'s
// (8080, 3000, 3002 and 3001), so both can run at once. A11Y_API_PORT, A11Y_WWW_PORT, A11Y_APP_PORT and
// A11Y_DOCS_PORT move them. The docs run a second time as production would (A11Y_DOCS_PRODUCTION_PORT), for what
// production alone hides: the team's pages. The site and the app run a second time as production would too
// (A11Y_WWW_MEASURED_PORT, A11Y_APP_MEASURED_PORT), with analytics on, for what analytics may and may not do in a
// browser (privacy.spec.ts); the docs' second run has analytics on as well. The operators' console runs twice: open
// (A11Y_SUDO_PORT), for its sign-in page, and behind a gate that refuses this machine (A11Y_SUDO_GATED_PORT), for the
// page it shows anyone outside.
import { join } from "node:path";

import type { App } from "./pages.ts";

const port = (name: string, fallback: number) => Number(process.env[name] || fallback);

export const ports = {
  api: port("A11Y_API_PORT", 18780),
  www: port("A11Y_WWW_PORT", 13780),
  app: port("A11Y_APP_PORT", 13783),
  docs: port("A11Y_DOCS_PORT", 13781),
  docsProduction: port("A11Y_DOCS_PRODUCTION_PORT", 13782),
  wwwMeasured: port("A11Y_WWW_MEASURED_PORT", 13784),
  appMeasured: port("A11Y_APP_MEASURED_PORT", 13785),
  sudo: port("A11Y_SUDO_PORT", 13786),
  sudoGated: port("A11Y_SUDO_GATED_PORT", 13787),
};

/** The console behind a gate that lets no one here in: every page but its probes is the plain refusal. */
export const sudoGatedOrigin = `http://127.0.0.1:${ports.sudoGated}`;

/** The docs as production serves them: APP_ENV=production, open (not coming soon). */
export const docsProductionOrigin = `http://127.0.0.1:${ports.docsProduction}`;

/**
 * The apps as production serves them with analytics on: their events go through each app's own /ingest to a PostHog
 * that's a closed port, so nothing leaves the machine.
 */
export const measuredOrigins = {
  www: `http://127.0.0.1:${ports.wwwMeasured}`,
  app: `http://127.0.0.1:${ports.appMeasured}`,
  docs: docsProductionOrigin,
};

/**
 * Each app's origin, on 127.0.0.1: a secure context, as localhost is, so the session's __Host- cookie is kept. A cookie
 * ignores the port, so www, the app and the docs share the theme's here, as an environment's sites do under its domain.
 */
export const origins: Record<App | "api", string> = {
  api: `http://127.0.0.1:${ports.api}`,
  www: `http://127.0.0.1:${ports.www}`,
  app: `http://127.0.0.1:${ports.app}`,
  docs: `http://127.0.0.1:${ports.docs}`,
  sudo: `http://127.0.0.1:${ports.sudo}`,
};

const auth = join(import.meta.dirname, "..", ".auth");

/** Where the signed-in member's session is kept between the sign-in (auth.setup.ts) and the pages that use it. */
export const memberState = join(auth, "member.json");

/** The invitee's session, kept the same way. */
export const inviteeState = join(auth, "invitee.json");

/** The developer's session, kept the same way. */
export const developerState = join(auth, "developer.json");

/** The session of the seeded account in two workspaces, kept the same way. */
export const severalState = join(auth, "several.json");

/** The invitation the member sends the invitee as they sign in (auth.setup.ts): its ID, for its page. */
export const invitationFile = join(auth, "invitation.json");
