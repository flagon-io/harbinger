"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

// A form in a section: its fields, then its submit at the bottom right over a rule.
export default function SettingsSectionForm() {
  return (
    <div className="w-full">
      <SettingsSection id="profile" title="Profile" description="Your name, as your workspaces show it.">
        <form className="flex flex-col gap-6" onSubmit={(e) => e.preventDefault()}>
          <FormField label="Name">{(control) => <Input {...control} defaultValue="Sam Rivera" />}</FormField>
          <div className="flex justify-end border-t pt-6">
            <Button type="submit">Save changes</Button>
          </div>
        </form>
      </SettingsSection>
    </div>
  );
}
