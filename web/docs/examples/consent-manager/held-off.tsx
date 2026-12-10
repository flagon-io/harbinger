"use client";

import { useState } from "react";

import {
  ConsentBanner,
  ConsentGate,
  ConsentPreferencesLink,
  ConsentProvider,
} from "@harbinger/ui/components/consent-manager";
import { createConsentStore } from "@harbinger/ui/lib/consent";

// A page for children, from a browser sending Global Privacy Control: advertising and personalization are held off
// and can't be chosen, so the banner asks only about analytics.
export default function ConsentManagerHeldOff() {
  const [store] = useState(() =>
    createConsentStore({
      policyVersion: "2026-12-10",
      gpc: true,
      children: true,
      storage: { get: () => null, set: () => {} },
    }),
  );
  return (
    <ConsentProvider policyVersion="2026-12-10" store={store}>
      <div className="flex w-full max-w-lg flex-col gap-4">
        <ConsentBanner />
        <ConsentGate purpose="analytics" />
        <ConsentGate purpose="personalization" />
        <ConsentGate purpose="advertising" />
        <ConsentPreferencesLink />
      </div>
    </ConsentProvider>
  );
}
