import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// A field and a button, at their real heights (h-9), so nothing moves when they arrive.
export default function SkeletonControl() {
  return (
    <div className="flex w-full flex-col gap-3">
      <Skeleton className="h-3.5 w-24" />
      <Skeleton className="h-9 w-full" />
      <Skeleton className="h-9 w-28 self-end" />
    </div>
  );
}
