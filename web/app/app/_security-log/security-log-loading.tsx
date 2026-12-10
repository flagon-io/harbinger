import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, ListSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { eventsSection } from "./security-log";

// A security log while it loads, under its page's header: the filter's three fields and its button, then the events'
// section in its words, with Export, and three rows, each an avatar and its time.
export function SecurityLogLoading() {
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
        <FieldSkeleton className="sm:flex-1" />
        <FieldSkeleton className="sm:w-40" />
        <FieldSkeleton className="sm:w-40" />
        <Skeleton className="h-9 w-24" />
      </div>
      <SettingsSection {...eventsSection} action={<ButtonSkeleton className="w-24" />}>
        <ListSkeleton label="Events" icon="size-8 rounded-full" rows={[["w-20"], ["w-20"], ["w-20"]]} wrap="title" />
      </SettingsSection>
    </div>
  );
}

function FieldSkeleton({ className }: { className: string }) {
  return (
    <div className={`flex flex-col gap-3 ${className}`}>
      <Skeleton className="h-3.5 w-16" />
      <Skeleton className="h-9 w-full" />
    </div>
  );
}
