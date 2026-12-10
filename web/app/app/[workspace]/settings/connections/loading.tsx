import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { ConnectionsHeader, connectionsSection } from "./connections-header";

// The connections while they load, as an owner sees them: the page's title and line, and the list with two rows.
export default function Loading() {
  return (
    <SettingsLoading header={<ConnectionsHeader />}>
      <SettingsSection {...connectionsSection}>
        <ListSkeleton label="The workspace's connections" rows={[["w-20"], ["w-20"]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
