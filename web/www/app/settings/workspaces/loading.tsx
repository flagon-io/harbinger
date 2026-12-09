import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "../_settings/settings-header";
import { WorkspacesHeader, workspacesSection } from "./workspaces-header";

// Your workspaces while they load: the page's words, the new workspace button, and two rows, each with its Open and
// its square menu button.
export default function Loading() {
  return (
    <SettingsLoading header={<WorkspacesHeader />}>
      <SettingsSection {...workspacesSection} action={<ButtonSkeleton className="w-36" />}>
        <ListSkeleton
          label={workspacesSection.title}
          rows={[
            ["w-16", "w-8"],
            ["w-16", "w-8"],
          ]}
          icon="size-5 rounded-sm"
        />
      </SettingsSection>
    </SettingsLoading>
  );
}
