"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";

export default function InputFile() {
  return (
    <div className="w-full">
      <FormField label="Attachment" description="PDF or image, up to 10 MB.">
        {(control) => <Input {...control} type="file" accept="application/pdf,image/*" />}
      </FormField>
    </div>
  );
}
