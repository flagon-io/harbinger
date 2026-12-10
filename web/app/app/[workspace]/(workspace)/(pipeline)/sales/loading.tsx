import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { pipelineIntro } from "./sales-sections";

// The board while it loads: the page's title, line and buttons, then four columns, each a stage's name and total over
// a card or two, as the board draws them.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <div className="max-w-4xl">
        <RecordHeader
          title="Pipeline"
          actions={
            <>
              <ButtonSkeleton className="w-16" />
              <ButtonSkeleton className="w-28" />
            </>
          }
        >
          <p>{pipelineIntro}</p>
        </RecordHeader>
      </div>
      <div className="-mx-4 overflow-hidden px-4 md:mx-0 md:px-0">
        <div className="flex w-max gap-4">
          {[2, 1, 2, 1].map((cards, i) => (
            <div key={i} className="flex w-72 shrink-0 flex-col gap-3 rounded-lg border bg-muted/40 p-3">
              <div className="flex flex-col gap-0.5">
                <SkeletonText className="w-24 text-sm" />
                <SkeletonText className="w-16 text-xs" />
              </div>
              {Array.from({ length: cards }, (_, j) => (
                <Skeleton key={j} className="h-24 w-full rounded-md" />
              ))}
            </div>
          ))}
        </div>
      </div>
    </LoadingRegion>
  );
}
