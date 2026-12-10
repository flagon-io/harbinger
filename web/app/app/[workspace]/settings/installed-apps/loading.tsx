import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { InstallationsHeader, installedSection } from "./installations-header";

// The installed apps while they load: the page's words, and the Installed section with two rows, each with Suspend
// and Uninstall. What's waiting, if anything, arrives with them.
export default function Loading() {
  return (
    <SettingsLoading header={<InstallationsHeader />}>
      <SettingsSection {...installedSection}>
        <ListSkeleton
          label={installedSection.title}
          rows={[
            ["w-20", "w-22"],
            ["w-20", "w-22"],
          ]}
          wrap="description"
        />
      </SettingsSection>
    </SettingsLoading>
  );
}
