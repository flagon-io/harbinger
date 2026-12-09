import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

export default function SkeletonText() {
  return (
    <div className="flex w-full flex-col gap-2">
      <Skeleton className="h-4 w-full" />
      <Skeleton className="h-4 w-11/12" />
      <Skeleton className="h-4 w-2/3" />
    </div>
  );
}
