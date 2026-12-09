import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// A workspace's page while it loads: its title and the line under it, where they'll be, at their sizes (the title's
// text-3xl line is h-9, the line's text-base h-6), so nothing moves when they arrive.
export function PageSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-2">
      <Skeleton className="h-9 w-64 max-w-full" />
      <Skeleton className="h-6 w-full max-w-md" />
    </div>
  );
}
