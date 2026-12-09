"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

// A form's actions: at the bottom right over a rule, the main one last, and the only one that submits.
export default function ButtonFormFooter() {
  return (
    <form className="flex w-full max-w-md flex-col gap-6" onSubmit={(e) => e.preventDefault()}>
      <FormField label="Workspace name">{(control) => <Input {...control} defaultValue="Acme Supply" />}</FormField>
      <div className="flex justify-end gap-2 border-t pt-6">
        <Button type="button" variant="outline">
          Cancel
        </Button>
        <Button type="submit">Save changes</Button>
      </div>
    </form>
  );
}
