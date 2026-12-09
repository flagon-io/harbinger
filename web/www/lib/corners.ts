import type { Environment } from "@harbinger/config";

// What the home page's corners say: facts about where the page is served from, and whose it is, never anything made
// up. Read as the page is served (one image runs in every environment): the environment, from APP_ENV, already
// checked; the region Fly runs the machine in (FLY_REGION, set by Fly, unset locally), shown only when it's a region's
// code, so nothing else that variable might hold reaches the page; and the year, at render.

const regionCode = /^[a-z]{3}$/;

/** The corners' two lines: where it runs, and the license and copyright. */
export function cornerLines(environment: Environment, region: string | undefined, now: Date) {
  const where = [
    // Production's name says nothing to a visitor: it's just the site.
    environment !== "production" && environment,
    region && regionCode.test(region) && region,
  ].filter(Boolean);
  return {
    start: where.join(" · ") || undefined,
    end: `MIT · ©${now.getUTCFullYear()} Flagon, Inc.`,
  };
}
