import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ListSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { mentionsSection, yourTasksSection } from "./tasks-sections";

// My tasks' sections while they load, in their words: the bar to complete, two tasks, and two mentions. The page draws
// it too while it asks the browser for its zone.
export function TasksLoading() {
  return (
    <div className="flex flex-col gap-10">
      <SettingsSection {...yourTasksSection}>
        <Skeleton className="h-12 w-full" />
        <ListSkeleton label="Your tasks" rows={[[], []]} />
      </SettingsSection>
      <SettingsSection {...mentionsSection}>
        <ListSkeleton label="Mentions" rows={[[], []]} wrap="description" />
      </SettingsSection>
    </div>
  );
}
