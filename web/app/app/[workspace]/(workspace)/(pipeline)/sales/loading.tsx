import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { pipelineIntro } from "./sales-sections";

// The board while it loads: the page's title, line and buttons, then four columns, each a stage's card, its name and
// total over a deal's card or two, as the board draws them.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <div className="max-w-4xl">
        <PageHeader
          title="Pipeline"
          actions={
            <>
              <ButtonSkeleton className="w-16" />
              <ButtonSkeleton className="w-28" />
            </>
          }
        >
          <p>{pipelineIntro}</p>
        </PageHeader>
      </div>
      <div className="-mx-4 overflow-hidden px-4 md:mx-0 md:px-0">
        <div className="flex w-max gap-4">
          {[2, 1, 2, 1].map((cards, i) => (
            <Card key={i} size="sm" className="w-72 shrink-0">
              <CardHeader>
                <CardTitle>
                  <SkeletonText className="w-24" />
                </CardTitle>
                <CardDescription>
                  <SkeletonText className="w-16" />
                </CardDescription>
              </CardHeader>
              <CardContent>
                {Array.from({ length: cards }, (_, j) => (
                  <Skeleton key={j} className="h-24 w-full rounded-xl" />
                ))}
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </LoadingRegion>
  );
}
