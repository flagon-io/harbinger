"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { InputOTP, InputOTPGroup, InputOTPSlot } from "@harbinger/ui/components/ui/input-otp";

export default function InputOTPOneGroup() {
  return (
    <FormField label="Recovery PIN">
      {(control) => (
        <InputOTP {...control} maxLength={4} inputMode="numeric" pattern="^[0-9]*$">
          <InputOTPGroup>
            {[0, 1, 2, 3].map((i) => (
              <InputOTPSlot key={i} index={i} />
            ))}
          </InputOTPGroup>
        </InputOTP>
      )}
    </FormField>
  );
}
