"use client";

import { CSPProvider as BaseCSPProvider } from "@base-ui/react/csp-provider";
import { createContext, useContext, useState, type ReactNode } from "react";

const NonceContext = createContext<string | undefined>(undefined);

/**
 * Hands the response's nonce to every component that writes an inline `<script>` or `<style>`, so the page's
 * Content-Security-Policy (contentSecurityPolicy in @harbinger/config) lets it run: Base UI's, through its own CSP
 * provider (the scripts that place a Slider's thumbs and a Tabs indicator before hydration), and any other, through
 * useNonce. The root layout reads the nonce from the request (nonceHeader) and passes it here, once, around
 * everything.
 *
 * Base UI's one style element, the rule hiding a Scroll Area's and a Select's native scrollbars, is turned off
 * instead: React hoists it into the head without the nonce when it renders on the server, so the policy would refuse
 * it. The rule is in globals.css.
 *
 * The first nonce is kept: the browser enforces the policy the page was first served with, so a refresh or a server
 * action that renders the layout again, with a new request's nonce, must not change the one elements are given.
 */
export function CSPProvider({ nonce, children }: { nonce?: string; children: ReactNode }) {
  const [served] = useState(nonce);
  return (
    <NonceContext value={served}>
      <BaseCSPProvider nonce={served} disableStyleElements>
        {children}
      </BaseCSPProvider>
    </NonceContext>
  );
}

/** The response's nonce, from CSPProvider, for an inline script or style element of ours or a library's. */
export function useNonce(): string | undefined {
  return useContext(NonceContext);
}
