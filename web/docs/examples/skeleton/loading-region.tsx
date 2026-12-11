import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// A page's top while it loads: its title in its own words, since they're known already, and a line in the type of
// the description that replaces it, so each is its real height. The region says "Loading…" to a screen reader once.
export default function SkeletonLoadingRegion() {
  return (
    <LoadingRegion className="flex w-full flex-col gap-2">
      <h2 className="font-semibold tracking-tight text-3xl">Sessions</h2>
      <SkeletonText className="w-2/3 text-base" />
      <div className="mt-4 flex items-center gap-3">
        <Skeleton className="size-8 rounded-full" />
        <SkeletonText className="w-40 text-sm" />
      </div>
    </LoadingRegion>
  );
}
