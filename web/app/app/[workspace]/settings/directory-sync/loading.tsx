import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import {
  activitySection,
  DirectorySyncHeader,
  endpointSection,
  syncsSection,
  testSection,
  tokensSection,
} from "./directory-sync-header";

// Directory sync while it loads, as an owner sees it: the page's words, the endpoint's line with its copy button, what
// it syncs (a row each, the domains' with its link), a token's row with its Revoke under the make button, the test's
// button, and a line of recent activity.
export default function Loading() {
  return (
    <SettingsLoading header={<DirectorySyncHeader />}>
      <SettingsSection {...endpointSection}>
        <div className="flex items-center gap-2 sm:max-w-xl">
          <Skeleton className="h-9 flex-1" />
          <ButtonSkeleton className="w-8" />
        </div>
      </SettingsSection>
      <SettingsSection {...syncsSection}>
        <ListSkeleton label="What directory sync keeps in step" rows={[[], ["w-32"], []]} />
      </SettingsSection>
      <SettingsSection {...tokensSection} action={<ButtonSkeleton className="w-32" />}>
        <ListSkeleton label="Directory sync tokens" rows={[["w-18"]]} />
      </SettingsSection>
      <SettingsSection {...testSection}>
        <ButtonSkeleton className="w-18" />
      </SettingsSection>
      <SettingsSection {...activitySection}>
        <SkeletonText className="w-80 max-w-full text-sm" />
      </SettingsSection>
    </SettingsLoading>
  );
}
