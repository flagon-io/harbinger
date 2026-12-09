"use client";

import { useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

const limit = 160;

// A limit, and how much is left, in the hint: read with the field, and updated as they type.
export default function TextareaWithCount() {
  const [bio, setBio] = useState("");
  return (
    <div className="w-full max-w-md">
      <FormField label="About you" description={`${limit - bio.length} characters left.`}>
        {(control) => <Textarea {...control} value={bio} maxLength={limit} onChange={(e) => setBio(e.target.value)} />}
      </FormField>
    </div>
  );
}
