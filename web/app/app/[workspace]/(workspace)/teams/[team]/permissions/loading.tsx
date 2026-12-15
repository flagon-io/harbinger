import { PageHeader } from "@harbinger/ui/components/page-header";
import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// A team's permissions while they load: the title's line, the finder, and the first group's place.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <PageHeader title={<SkeletonText className="w-64" />} />
      <div className="flex flex-col gap-4">
        <Skeleton className="h-9 w-full sm:w-72" />
        <Skeleton className="h-64 w-full rounded-lg" />
      </div>
    </LoadingRegion>
  );
}
