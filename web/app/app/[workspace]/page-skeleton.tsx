import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";

// A workspace's page while it loads: its title and the line under it, where they'll be, each in the type it will be
// (the title's text-3xl, the line's text-base, which takes three lines on a phone), so nothing moves when they arrive.
export function PageSkeleton() {
  return (
    <LoadingRegion className="flex flex-col gap-2">
      <SkeletonText className="w-64 text-3xl font-semibold tracking-tight" />
      <div>
        <SkeletonText className="w-full max-w-md" />
        <SkeletonText className="w-full sm:hidden" />
        <SkeletonText className="w-1/2 sm:hidden" />
      </div>
    </LoadingRegion>
  );
}
