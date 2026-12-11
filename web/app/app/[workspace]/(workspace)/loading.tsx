import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// The overview while it's asked for, shown at once on a click, inside the sidebar and header, which stay: its welcome
// and the line under it, centred, in the type they'll be in, the palette's field, and its two columns, so nothing moves
// when they arrive.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col gap-10">
      <div className="mx-auto flex w-full max-w-2xl flex-col items-center gap-6 pt-4 md:pt-10">
        <div className="flex w-full flex-col items-center gap-2">
          <SkeletonText className="w-72 max-w-full text-3xl font-semibold tracking-tight" />
          <SkeletonText className="w-80 max-w-full" />
        </div>
        <Skeleton className="h-14 w-full rounded-xl" />
      </div>
      <div className="grid gap-6 md:grid-cols-2">
        <Skeleton className="h-40 rounded-xl" />
        <Skeleton className="h-40 rounded-xl" />
      </div>
    </LoadingRegion>
  );
}
