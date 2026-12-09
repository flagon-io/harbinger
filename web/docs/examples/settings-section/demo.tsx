"use client";

import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";

export default function SettingsSectionDemo() {
  return (
    <div className="w-full">
      <SettingsSection
        id="workspace-details"
        title="Workspace"
        description="What people see when they open Acme Supply."
        action={
          <Button variant="outline" size="sm">
            Edit
          </Button>
        }
      >
        <FactList
          facts={[
            ["Name", "Acme Supply"],
            ["Address", "acme-supply"],
            ["Created", "Dec 8, 2026"],
          ]}
        />
      </SettingsSection>
    </div>
  );
}
