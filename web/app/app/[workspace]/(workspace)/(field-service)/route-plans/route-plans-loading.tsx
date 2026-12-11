import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, ListSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { dayPlansSection, planSection } from "./route-plans-sections";

// A day's plans while they load, below the page's title: the day and its buttons, the planning form's fields, and the
// day's plans' section with two rows. Drawn on the server, for loading.tsx and for the page while it asks the zone.
export function RoutePlansLoading() {
  return (
    <div className="flex flex-col gap-10">
      <div className="flex flex-col gap-3">
        <Skeleton className="h-5 w-56" />
        <div className="flex flex-wrap gap-2">
          <ButtonSkeleton className="w-32" />
          <ButtonSkeleton className="w-28" />
          <Skeleton className="h-8 w-40" />
        </div>
      </div>
      <SettingsSection {...planSection}>
        <div className="flex flex-col gap-6">
          <Skeleton className="h-9 w-full sm:max-w-md" />
          <Skeleton className="h-16 w-full" />
          <div className="grid gap-4 sm:grid-cols-2">
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
          </div>
        </div>
      </SettingsSection>
      <SettingsSection {...dayPlansSection}>
        <ListSkeleton label="The day's plans" rows={[[], []]} />
      </SettingsSection>
    </div>
  );
}
