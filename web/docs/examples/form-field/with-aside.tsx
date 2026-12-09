"use client";

import Link from "next/link";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function FormFieldWithAside() {
  return (
    <div className="w-full max-w-sm">
      <FormField
        label="Password"
        aside={
          <Link href="/design-system/components/form-field" className="text-sm text-muted-foreground hover:underline">
            Forgot password?
          </Link>
        }
      >
        {(control) => <Input {...control} type="password" autoComplete="current-password" />}
      </FormField>
    </div>
  );
}
