import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SettingsSkeleton } from "../_settings/settings-header";

// The theme section while it loads: its heading and line, then the three cards (a 96px drawing over a 61px label).
export default function Loading() {
  return (
    <SettingsSkeleton>
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <div className="flex h-6 items-center">
            <Skeleton className="h-4 w-16" />
          </div>
          <div className="flex h-5 items-center">
            <Skeleton className="h-3.5 w-80 max-w-full" />
          </div>
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-39.5 rounded-lg" />
          ))}
        </div>
      </div>
    </SettingsSkeleton>
  );
}
