import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// A member's access while it loads: the title's line and its line, and the first group's place.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <PageHeader title={<SkeletonText className="w-64" />}>
        <SkeletonText className="w-2/3" />
      </PageHeader>
      <Skeleton className="h-64 w-full rounded-lg" />
    </LoadingRegion>
  );
}
