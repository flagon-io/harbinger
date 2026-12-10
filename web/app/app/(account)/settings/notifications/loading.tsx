import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ListSkeleton, SettingsLoading } from "../_settings/settings-header";
import { addressSection, categoriesSection, NotificationsHeader, workspacesSection } from "./notifications-sections";

// Notifications while they load: the page's words, the default address's select, a workspace's row and the kinds of
// notification, each a skeleton where its value will be.
export default function Loading() {
  return (
    <SettingsLoading header={<NotificationsHeader />}>
      <SettingsSection {...addressSection}>
        <Skeleton className="h-8 w-full sm:w-72" />
      </SettingsSection>
      <SettingsSection {...workspacesSection}>
        <ListSkeleton label="Your workspaces" icon="size-5 rounded-sm" rows={[["w-72"]]} />
      </SettingsSection>
      <SettingsSection {...categoriesSection}>
        <ListSkeleton label="Kinds of notification" rows={[["w-8"], ["w-8"]]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
