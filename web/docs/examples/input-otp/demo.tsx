"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from "@harbinger/ui/components/ui/input-otp";

export default function InputOTPDemo() {
  return (
    <FormField label="Code" description="We sent a six-digit code to sam@example.com.">
      {(control) => (
        <InputOTP {...control} maxLength={6} inputMode="numeric" pattern="^[0-9]*$" autoComplete="one-time-code">
          <InputOTPGroup>
            {[0, 1, 2].map((i) => (
              <InputOTPSlot key={i} index={i} />
            ))}
          </InputOTPGroup>
          <InputOTPSeparator />
          <InputOTPGroup>
            {[3, 4, 5].map((i) => (
              <InputOTPSlot key={i} index={i} />
            ))}
          </InputOTPGroup>
        </InputOTP>
      )}
    </FormField>
  );
}
