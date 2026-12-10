import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { IntegrationsHeader, integrationsSection } from "./integrations-header";

// The integrations while they load, as an owner sees them: the page's title and line, and the list with two rows.
export default function Loading() {
  return (
    <SettingsLoading header={<IntegrationsHeader />}>
      <SettingsSection {...integrationsSection}>
        <ListSkeleton label="The workspace's integrations" rows={[["w-20"], ["w-20"]]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
