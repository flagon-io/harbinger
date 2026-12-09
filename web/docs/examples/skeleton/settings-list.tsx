import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// A settings list while it loads, drawn at its sizes: the section's heading and line, then its bordered rows, each a
// name, a line under it and the row's button. The same shape as what replaces it.
export default function SkeletonSettingsList() {
  return (
    <div className="flex w-full flex-col gap-4" role="status" aria-busy="true" aria-label="Loading sessions">
      <div className="flex flex-col gap-2">
        <Skeleton className="h-5 w-32" />
        <Skeleton className="h-4 w-72 max-w-full" />
      </div>
      <div className="flex flex-col divide-y rounded-lg border">
        {[0, 1, 2].map((row) => (
          <div key={row} className="flex items-center gap-4 px-4 py-3">
            <div className="flex flex-1 flex-col gap-2">
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-3.5 w-56 max-w-full" />
            </div>
            <Skeleton className="h-8 w-20" />
          </div>
        ))}
      </div>
    </div>
  );
}
