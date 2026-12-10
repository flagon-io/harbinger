"use client";

import { usePathname } from "next/navigation";
import { useEffect } from "react";

import type { BrowserAnalytics } from "@harbinger/config/analytics";

import { analytics } from "@harbinger/ui/lib/analytics";
import { useNonce } from "@harbinger/ui/components/csp-provider";

/**
 * The page's analytics, in the root layout, inside CSPProvider: starts PostHog once the page is idle, with the settings
 * the server read (browserAnalytics in @harbinger/config/analytics), or null when they're off or the request carried
 * Global Privacy Control, and counts each page as its path changes. Renders nothing.
 */
export function Analytics({ settings }: { settings: BrowserAnalytics | null }) {
  const nonce = useNonce();
  const pathname = usePathname();
  useEffect(() => {
    analytics.start(settings, { nonce });
  }, [settings, nonce]);
  useEffect(() => {
    analytics.trackPageview(pathname);
  }, [pathname]);
  return null;
}

/** Says who's signed in, by their user ID alone, wherever the page has them. Renders nothing. */
export function Identify({ userId }: { userId: string }) {
  useEffect(() => {
    analytics.identify(userId);
  }, [userId]);
  return null;
}
