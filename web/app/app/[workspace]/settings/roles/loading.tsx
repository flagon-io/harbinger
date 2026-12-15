import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { RolesHeader, rolesSection } from "./roles-header";

// The roles while they load: the page's words, and the three built-in roles' rows.
export default function Loading() {
  return (
    <SettingsLoading header={<RolesHeader />}>
      <SettingsSection {...rolesSection}>
        <ListSkeleton label="Roles" rows={[[], [], []]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
