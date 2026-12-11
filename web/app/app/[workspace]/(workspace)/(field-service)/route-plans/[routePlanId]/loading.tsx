import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import {
  ButtonSkeleton,
  FactsSkeleton,
  SettingsHeader,
  SettingsLoading,
  TitleSkeleton,
} from "@/app/(account)/settings/_settings/settings-header";

import { planFactsSection, planMapSection, routesSection } from "../route-plans-sections";

// A route plan while it loads: its day (the API's), the way back to the day, what was planned, each route's place and
// where the map will be.
export default function Loading() {
  return (
    <SettingsLoading header={<SettingsHeader title={<TitleSkeleton />} />}>
      <div>
        <ButtonSkeleton className="w-36" />
      </div>
      <SettingsSection {...planFactsSection}>
        <FactsSkeleton terms={["For", "Hours", "Travel", "Planned", "Applied"]} />
      </SettingsSection>
      <SettingsSection {...routesSection}>
        <Skeleton className="h-40 w-full" />
      </SettingsSection>
      <SettingsSection {...planMapSection}>
        <Skeleton className="h-112 w-full" />
      </SettingsSection>
    </SettingsLoading>
  );
}
