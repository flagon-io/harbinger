import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ReferenceShell } from "@/components/reference/shell";

// The reference's front page while the API's document is read (the first time a server reads it): the page's own
// heading, a line where the API's description goes, then the shapes of what follows, in its type: the four facts
// (where it is, signing in, errors, the document itself), the first example, and the groups' cards, each a heading
// and its operations' rows. The sidebar lists the section's pages, the reference's own once it's read.
export default function Loading() {
  return (
    <ReferenceShell>
      <LoadingRegion className="mx-auto max-w-measure">
        <p className="text-sm font-semibold tracking-wide text-brand uppercase">API</p>
        <h1 className="mt-2 font-semibold tracking-tight text-4xl">API reference</h1>
        <SkeletonText className="mt-3 w-full max-w-md text-lg" />
        <div className="mt-10 grid items-start gap-8">
          <div className="flex flex-col gap-6 text-sm">
            {["w-20", "w-28", "w-14", "w-20"].map((term, i) => (
              <div key={i}>
                <SkeletonText className={term} />
                <SkeletonText className="mt-1 w-full max-w-sm" />
              </div>
            ))}
          </div>
          <Skeleton className="h-28 rounded-xl" />
        </div>
        <div className="mt-14 grid items-start gap-6 md:grid-cols-2">
          {[0, 1].map((group) => (
            <div key={group} className="flex flex-col rounded-xl border">
              <div className="border-b p-5">
                <SkeletonText className="w-32 font-semibold tracking-tight text-xl" />
              </div>
              <div className="flex flex-col p-2">
                {[0, 1, 2].map((row) => (
                  <div key={row} className="grid grid-cols-[4.5rem_minmax(0,1fr)] items-center gap-3 px-3 py-2 text-sm">
                    <Skeleton className="h-5 w-12 rounded-full" />
                    <span className="flex flex-col">
                      <SkeletonText className="w-40" />
                      <SkeletonText className="w-32 text-xs" />
                    </span>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </LoadingRegion>
    </ReferenceShell>
  );
}
