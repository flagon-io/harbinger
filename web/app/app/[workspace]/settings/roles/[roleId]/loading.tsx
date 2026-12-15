import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SettingsLoading, SettingsHeader, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { permissionsSection } from "./role-sections";

// A role while it loads: its title's line, then its permissions' first group.
export default function Loading() {
  return (
    <SettingsLoading header={<SettingsHeader title={<TitleSkeleton />} />}>
      <SettingsSection {...permissionsSection}>
        <div className="flex flex-col gap-4">
          <Skeleton className="h-9 w-full sm:w-72" />
          <Skeleton className="h-64 w-full rounded-lg" />
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
