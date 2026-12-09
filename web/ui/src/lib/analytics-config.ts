// PostHog's configuration, imported with posthog-js once the page is idle (./analytics.ts), so neither it nor the URL
// sanitizing it runs is in a page's first load.
import type { PostHogConfig } from "posthog-js";

import { type BrowserAnalytics, ingestPath, sanitizeEvent } from "@harbinger/config/analytics";

/** How the page is recorded: the response's nonce for PostHog's scripts, and whether every word is masked. */
export type AnalyticsOptions = { nonce?: string; maskAllText: boolean };

/**
 * The PostHog configuration, chosen for privacy first (docs/engineering/observability.md#privacy):
 *
 * - Memory persistence: no cookie and nothing in the browser's storage, so no banner asks anyone's consent. A visitor
 *   is someone new on each full page load; a signed-in person is identified again, by their user ID alone (a page
 *   loaded signed in starts as them: ./analytics.ts's bootstrap).
 * - Persons only for the identified, so an anonymous visitor never becomes a profile, and reuseAnonymousId: signing
 *   in on a page never merges that page's anonymous visitor into the person. Each load's visitor is new, so merging
 *   would pile a new ID onto someone every time they signed in, and tie what they did signed out to them.
 * - No autocapture of clicks or forms, no heatmaps: the events are the pages, the exceptions and the few we name.
 * - Pageviews counted by the page as its path changes (trackPageview), never by PostHog's own history listener too.
 * - Replay masks every input, and every word and picture wherever [data-private] marks a part of the page (sign-in,
 *   the product), or everywhere for someone signed in.
 * - Every URL cut to its path and its campaign (sanitizeEvent), and no location looked up from the address PostHog
 *   sees, which is ours (the proxy forwards none of the visitor's).
 */
export function analyticsConfig(settings: BrowserAnalytics, options: AnalyticsOptions): Partial<PostHogConfig> {
  const withNonce = <T extends HTMLElement & { nonce: string }>(element: T): T => {
    if (options.nonce) element.nonce = options.nonce;
    return element;
  };
  return {
    api_host: ingestPath,
    ui_host: settings.uiHost,
    defaults: "2026-08-30",
    persistence: "memory",
    person_profiles: "identified_only",
    reuseAnonymousId: true,
    autocapture: false,
    capture_dead_clicks: false,
    enable_heatmaps: false,
    capture_pageview: false,
    capture_pageleave: true,
    capture_exceptions: true,
    mask_personal_data_properties: true,
    session_recording: {
      maskAllInputs: true,
      maskTextSelector: options.maskAllText ? "*" : "[data-private]",
      // A picture where words are masked (someone's avatar) isn't recorded either.
      blockSelector: options.maskAllText ? "img" : "[data-private] img",
    },
    before_send: (event) => event && sanitizeEvent(event, settings.environment),
    // PostHog's own scripts (replay, exceptions, surveys) and styles, loaded from /ingest, carry the page's nonce.
    prepare_external_dependency_script: withNonce,
    prepare_external_dependency_stylesheet: withNonce,
  };
}
