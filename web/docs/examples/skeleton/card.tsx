import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

export default function SkeletonCard() {
  return (
    <div className="flex w-full flex-col gap-3 rounded-xl border p-4">
      <Skeleton className="aspect-video w-full rounded-lg" />
      <Skeleton className="h-4 w-2/3" />
      <Skeleton className="h-4 w-1/2" />
    </div>
  );
}
