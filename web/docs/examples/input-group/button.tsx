"use client";

import { EyeIcon, EyeOffIcon } from "lucide-react";
import { useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@harbinger/ui/components/ui/input-group";

// A button inside the field: showing the password. Its name stays the same; aria-pressed says which way it is.
export default function InputGroupButtonExample() {
  const [shown, setShown] = useState(false);
  return (
    <div className="w-full max-w-sm">
      <FormField label="Password">
        {(control) => (
          <InputGroup>
            <InputGroupInput {...control} type={shown ? "text" : "password"} autoComplete="new-password" />
            <InputGroupAddon align="inline-end">
              <InputGroupButton
                size="icon-xs"
                aria-label="Show password"
                aria-pressed={shown}
                onClick={() => setShown(!shown)}
              >
                {shown ? <EyeOffIcon /> : <EyeIcon />}
              </InputGroupButton>
            </InputGroupAddon>
          </InputGroup>
        )}
      </FormField>
    </div>
  );
}
