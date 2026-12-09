import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SettingsSkeleton } from "../../_settings/settings-header";

// The form while it loads, drawn at its sizes: name and expiration (a label, its control, the line under it), then
// the scopes (their legend and line, and the table: today's catalog is two areas, one of two scopes under a row
// choosing both), and the buttons over their rule. A new scope adds a row here in the same change.
export default function Loading() {
  return (
    <SettingsSkeleton lines={2}>
      <div className="flex flex-col gap-6">
        <div className="flex flex-col gap-7">
          <FieldSkeleton control="w-full sm:max-w-md" />
          <FieldSkeleton control="w-full sm:w-72" />
          <div className="flex flex-col gap-3">
            <div className="flex h-5 items-center">
              <Skeleton className="h-3.5 w-16" />
            </div>
            <div className="flex h-5 items-center">
              <Skeleton className="h-3.5 w-80 max-w-full" />
            </div>
            <div className="flex flex-col divide-y rounded-lg border">
              {[1, 3].map((rows) => (
                <div key={rows} className="py-1.5">
                  {Array.from({ length: rows }, (_, i) => (
                    <div key={i} className="flex h-8 items-center gap-3 px-4">
                      <Skeleton className="size-4 rounded-sm" />
                      <Skeleton className="h-3.5 w-36" />
                      <Skeleton className="ms-auto hidden h-3.5 w-72 sm:block" />
                    </div>
                  ))}
                </div>
              ))}
            </div>
          </div>
        </div>
        <div className="flex justify-end gap-2 border-t pt-6">
          <Skeleton className="h-9 w-20" />
          <Skeleton className="h-9 w-36" />
        </div>
      </div>
    </SettingsSkeleton>
  );
}

function FieldSkeleton({ control }: { control: string }) {
  return (
    <div className="flex flex-col gap-3">
      <div className="flex h-3.5 items-center">
        <Skeleton className="h-3.5 w-24" />
      </div>
      <Skeleton className={`h-9 ${control}`} />
      <div className="flex h-5 items-center">
        <Skeleton className="h-3.5 w-56" />
      </div>
    </div>
  );
}
