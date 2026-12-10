"use client";

import { useState } from "react";

import {
  ConsentBanner,
  ConsentGate,
  ConsentPreferencesLink,
  ConsentProvider,
  DoNotSellLink,
} from "@harbinger/ui/components/consent-manager";
import { createConsentStore } from "@harbinger/ui/lib/consent";

// A workspace's public page with an analytics tag and an advertising one, each behind a gate. The choice is kept in
// memory here, so the preview asks again on every visit and this site keeps nothing.
export default function ConsentManagerDemo() {
  const [store] = useState(() =>
    createConsentStore({ policyVersion: "2026-12-10", storage: { get: () => null, set: () => {} } }),
  );
  return (
    <ConsentProvider policyVersion="2026-12-10" store={store}>
      <div className="flex w-full max-w-lg flex-col gap-4">
        <ConsentBanner />
        <p className="text-sm">
          Analytics:{" "}
          <ConsentGate purpose="analytics" fallback={<strong className="font-medium">waiting</strong>}>
            <strong className="font-medium">loaded</strong>
          </ConsentGate>
          . Advertising:{" "}
          <ConsentGate purpose="advertising" fallback={<strong className="font-medium">waiting</strong>}>
            <strong className="font-medium">loaded</strong>
          </ConsentGate>
          .
        </p>
        <div className="flex flex-wrap gap-4 text-sm">
          <ConsentPreferencesLink />
          <DoNotSellLink />
        </div>
      </div>
    </ConsentProvider>
  );
}
