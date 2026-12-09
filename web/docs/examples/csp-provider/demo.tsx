"use client";

import { useNonce } from "@harbinger/ui/components/csp-provider";
import { Slider } from "@harbinger/ui/components/ui/slider";

// What CSPProvider hands down: this response's nonce, which a Slider's script and input-otp's style element carry so
// the page's Content-Security-Policy lets them run. Whether it arrived, never its value.
export default function CSPProviderDemo() {
  const nonce = useNonce();
  return (
    <div className="flex w-full max-w-sm flex-col gap-4">
      <p>
        The nonce: <strong className="font-medium">{nonce ? "handed down" : "missing"}</strong>
      </p>
      <Slider defaultValue={[40]} aria-label="A slider, its thumb placed by an inline script" />
    </div>
  );
}
