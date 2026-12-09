"use client";

import { useRef, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from "@harbinger/ui/components/ui/input-otp";

// It submits itself once the last digit is in; a wrong code comes back as the field's error. Try anything but 123456.
export default function InputOTPSubmitOnComplete() {
  const form = useRef<HTMLFormElement>(null);
  const [error, setError] = useState<string>();
  return (
    <form
      ref={form}
      onSubmit={(e) => {
        e.preventDefault();
        const code = new FormData(e.currentTarget).get("code");
        setError(code === "123456" ? undefined : "That code isn't right, or it has expired.");
      }}
    >
      <FormField label="Code" error={error}>
        {(control) => (
          <InputOTP
            {...control}
            name="code"
            maxLength={6}
            inputMode="numeric"
            pattern="^[0-9]*$"
            autoComplete="one-time-code"
            onComplete={() => form.current?.requestSubmit()}
          >
            {/* The slots only paint the code; the input behind them is what's marked invalid. */}
            <InputOTPGroup>
              {[0, 1, 2].map((i) => (
                <InputOTPSlot key={i} index={i} aria-invalid={control["aria-invalid"]} />
              ))}
            </InputOTPGroup>
            <InputOTPSeparator />
            <InputOTPGroup>
              {[3, 4, 5].map((i) => (
                <InputOTPSlot key={i} index={i} aria-invalid={control["aria-invalid"]} />
              ))}
            </InputOTPGroup>
          </InputOTP>
        )}
      </FormField>
    </form>
  );
}
