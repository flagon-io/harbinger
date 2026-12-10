"use client";

import type { ComponentProps } from "react";

import { cn } from "cn";

import { useNonce } from "@harbinger/ui/components/csp-provider";
import {
  InputOTPGroup as ShadcnInputOTPGroup,
  InputOTP as ShadcnInputOTP,
  InputOTPSlot as ShadcnInputOTPSlot,
} from "@harbinger/ui/components/ui/input-otp";

export { InputOTPSeparator } from "@harbinger/ui/components/ui/input-otp";

/**
 * shadcn's InputOTP, given the response's nonce (CSPProvider): the input-otp library adds a `<style>` element to the
 * page as it mounts, which the Content-Security-Policy refuses without it. Import the input from here, never from
 * shadcn's file; the apps' lint says so. It spans its field, as every other input does.
 *
 * shadcn override: input-otp-nonce
 */
export function InputOTP({ containerClassName, ...props }: ComponentProps<typeof ShadcnInputOTP>) {
  const nonce = useNonce();
  return <ShadcnInputOTP nonce={nonce} containerClassName={cn("w-full", containerClassName)} {...props} />;
}

/** A group of slots, sharing the input's width with the other groups. */
export function InputOTPGroup({ className, ...props }: ComponentProps<typeof ShadcnInputOTPGroup>) {
  return <ShadcnInputOTPGroup className={cn("flex-1", className)} {...props} />;
}

/** One character's slot: wide and tall enough to read and tap, its character larger than body text. */
export function InputOTPSlot({ className, ...props }: ComponentProps<typeof ShadcnInputOTPSlot>) {
  return <ShadcnInputOTPSlot className={cn("h-12 flex-1 text-lg", className)} {...props} />;
}
