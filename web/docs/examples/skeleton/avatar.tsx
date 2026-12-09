import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

export default function SkeletonAvatar() {
  return (
    <div className="flex items-center gap-3">
      <Skeleton className="size-8 rounded-full" />
      <Skeleton className="size-10 rounded-full" />
      <Skeleton className="size-10 rounded-lg" />
    </div>
  );
}
