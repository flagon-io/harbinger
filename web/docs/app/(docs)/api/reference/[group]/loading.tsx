import Link from "next/link";

import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ReferenceShell } from "@/components/reference/shell";

// A group of operations while the API's document is read (the first time a server reads it): the way back to the
// reference, then the group's name and line in their type, its index of operations (a row each), and the first
// operation's place.
export default function Loading() {
  return (
    <ReferenceShell reference={null}>
      <LoadingRegion>
        <p className="text-sm font-semibold tracking-wide text-brand uppercase">
          <Link href="/api/reference" className="hover:underline hover:underline-offset-4">
            API reference
          </Link>
        </p>
        <SkeletonText className="mt-2 w-48 font-display text-4xl" />
        <SkeletonText className="mt-3 w-full max-w-md text-lg" />
        <div className="mt-8 mb-4 flex max-w-measure flex-col rounded-xl border p-2">
          {[0, 1, 2].map((row) => (
            <div key={row} className="grid grid-cols-[4.5rem_minmax(0,1fr)_auto] items-center gap-3 px-3 py-2 text-sm">
              <Skeleton className="h-5 w-12 rounded-full" />
              <SkeletonText className="w-40" />
              <SkeletonText className="hidden w-32 text-xs sm:block" />
            </div>
          ))}
        </div>
        <Skeleton className="mt-12 h-96 rounded-xl" />
      </LoadingRegion>
    </ReferenceShell>
  );
}
