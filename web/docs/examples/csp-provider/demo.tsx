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
      <p id="csp-provider-slider" className="text-sm text-muted-foreground">
        A slider, its thumb placed by an inline script
      </p>
      <Slider defaultValue={[40]} aria-labelledby="csp-provider-slider" />
    </div>
  );
}
