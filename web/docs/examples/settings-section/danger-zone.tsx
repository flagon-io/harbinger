"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@harbinger/ui/components/ui/item";
import { toast } from "@harbinger/ui/components/ui/toast";

// What can't be undone, last on the page: the heading in the destructive color, each action a row with a
// ConfirmButton.
export default function SettingsSectionDangerZone() {
  return (
    <div className="w-full">
      <SettingsSection
        id="danger-zone"
        title="Danger zone"
        description="What can't be undone. Only an owner sees this."
        destructive
      >
        <ul aria-label="Danger zone" className="flex flex-col rounded-lg border">
          <Item render={<li />} className="rounded-none">
            <ItemContent>
              <ItemTitle id="delete-workspace-title">Delete Acme Supply</ItemTitle>
              <ItemDescription>Every record in it is deleted, for everyone.</ItemDescription>
            </ItemContent>
            <ItemActions>
              <ConfirmButton
                label="Delete workspace"
                variant="destructive"
                title="Delete Acme Supply?"
                description="Every record in it is deleted, for everyone. This can't be undone."
                confirm="Delete workspace"
                action={async () => undefined}
                onConfirmed={() => {
                  toast.add({ title: "Acme Supply deleted", type: "success" });
                  document.getElementById("danger-zone")?.focus();
                }}
              />
            </ItemActions>
          </Item>
        </ul>
      </SettingsSection>
    </div>
  );
}
