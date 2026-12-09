"use client";

import type { ComponentProps } from "react";

import { useNonce } from "@harbinger/ui/components/csp-provider";
import { InputOTP as ShadcnInputOTP } from "@harbinger/ui/components/ui/input-otp";

export { InputOTPGroup, InputOTPSeparator, InputOTPSlot } from "@harbinger/ui/components/ui/input-otp";

/**
 * shadcn's InputOTP, given the response's nonce (CSPProvider): the input-otp library adds a `<style>` element to the
 * page as it mounts, which the Content-Security-Policy refuses without it. Import the input from here, never from
 * shadcn's file; the apps' lint says so.
 *
 * shadcn override: input-otp-nonce
 */
export function InputOTP(props: ComponentProps<typeof ShadcnInputOTP>) {
  const nonce = useNonce();
  return <ShadcnInputOTP nonce={nonce} {...props} />;
}
