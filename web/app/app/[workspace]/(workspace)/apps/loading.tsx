import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

import { homeSectionWords, marketplaceLine } from "./apps-sections";

// The marketplace while it loads: its title and line, the categories' column, the search, and the home's first
// sections in their words, each with cards of an icon, a name, a type line and a summary.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-col">
      <SettingsHeader title="Apps">
        <p>{marketplaceLine}</p>
      </SettingsHeader>
      <div className="flex flex-col gap-8 lg:grid lg:grid-cols-[12rem_minmax(0,1fr)]">
        <div className="flex flex-col gap-2">
          {Array.from({ length: 8 }, (_, i) => (
            <SkeletonText key={i} className="w-36" />
          ))}
        </div>
        <div className="flex min-w-0 flex-col gap-10">
          <Skeleton className="h-9 w-full" />
          {(["recent", "bundles"] as const).map((id) => (
            <section key={id} className="flex flex-col gap-4">
              <div className="flex flex-col gap-1">
                <h2 className="font-semibold tracking-tight text-xl">{homeSectionWords[id].title}</h2>
                <p className="text-sm text-muted-foreground">{homeSectionWords[id].description}</p>
              </div>
              <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                {Array.from({ length: 3 }, (_, i) => (
                  <div key={i} className="flex flex-col gap-3 rounded-lg border p-4">
                    <div className="flex items-center gap-3">
                      <Skeleton className="size-10 rounded-md" />
                      <div className="flex flex-col gap-1">
                        <SkeletonText className="w-28" />
                        <SkeletonText className="w-20" />
                      </div>
                    </div>
                    <SkeletonText className="w-full" />
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      </div>
    </LoadingRegion>
  );
}
