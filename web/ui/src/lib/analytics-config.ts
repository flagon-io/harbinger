// PostHog's configuration, imported with posthog-js once the page is idle (./analytics.ts), so neither it nor the URL
// sanitizing it runs is in a page's first load.
import type { PostHogConfig } from "posthog-js";

import { type BrowserAnalytics, ingestPath, sanitizeEvent } from "@harbinger/config/analytics";

/** How the page is measured: the response's nonce, for PostHog's scripts and styles. */
export type AnalyticsOptions = { nonce?: string };

/**
 * The PostHog configuration, chosen so nothing is stored on anyone's device and no banner asks anyone's consent
 * (docs/engineering/observability.md#privacy):
 *
 * - Memory persistence: no cookie and nothing in the browser's storage, local or session. A visitor is someone new on
 *   each full page load; a signed-in person is identified again, by their user ID alone (a page loaded signed in
 *   starts as them: ./analytics.ts's bootstrap).
 * - Persons only for the identified, so an anonymous visitor never becomes a profile, and reuseAnonymousId: signing
 *   in on a page never merges that page's anonymous visitor into the person. Each load's visitor is new, so merging
 *   would pile a new ID onto someone every time they signed in, and tie what they did signed out to them.
 * - Nothing that keeps state in the browser or records what someone does: no session replay, no surveys, product
 *   tours, conversations or web experiments, and no feature flags, which also means no remote configuration: the
 *   project's settings can't turn any of it on. No autocapture of clicks or forms, no rage or dead clicks, no
 *   heatmaps, no web vitals.
 * - Pageviews counted by the page as its path changes (trackPageview), never by PostHog's own history listener too.
 * - Every URL cut to its path and its campaign (sanitizeEvent), and no location looked up from the address PostHog
 *   sees, which is ours (the proxy forwards none of the visitor's).
 * - Session replay, should it ever be turned on, masks every input, every word and every picture. It stays off: if
 *   it's ever wanted, it's something a person opts into, never a default.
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
    rageclick: false,
    capture_dead_clicks: false,
    enable_heatmaps: false,
    capture_performance: false,
    capture_pageview: false,
    capture_pageleave: true,
    capture_exceptions: true,
    mask_personal_data_properties: true,
    advanced_disable_flags: true,
    disable_session_recording: true,
    disable_surveys: true,
    disable_product_tours: true,
    disable_conversations: true,
    disable_web_experiments: true,
    session_recording: { maskAllInputs: true, maskTextSelector: "*", blockSelector: "img" },
    before_send: (event) => event && sanitizeEvent(event, settings.environment),
    // PostHog's own scripts and styles, loaded from /ingest, carry the page's nonce.
    prepare_external_dependency_script: withNonce,
    prepare_external_dependency_stylesheet: withNonce,
  };
}
