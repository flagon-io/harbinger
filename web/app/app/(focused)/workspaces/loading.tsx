import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PickerColumn } from "./picker-column";

// The page while your workspaces are listed, in its own column: its words, two rows in the shape of a workspace's, and
// the way to make another.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col">
      <PickerColumn>
        <div className="flex flex-col gap-2">
          {[0, 1].map((row) => (
            <div key={row} className="flex items-center gap-3.5 rounded-md border px-4 py-3.5">
              <Skeleton className="size-8 shrink-0 rounded-lg" />
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <SkeletonText className="w-36" />
                <SkeletonText className="w-56 max-w-full" />
              </div>
            </div>
          ))}
        </div>
        <div className="flex justify-center">
          <Skeleton className="h-9 w-40 rounded-md" />
        </div>
      </PickerColumn>
    </LoadingRegion>
  );
}
