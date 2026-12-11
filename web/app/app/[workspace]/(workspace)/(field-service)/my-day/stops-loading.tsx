import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { stopsSection } from "./my-day-sections";

// The day while it loads, or while the browser says which zone it's in: the day's line and its buttons, then the
// stops' section in its words with two stops' cards, each its title, its line, its address and its buttons, at their sizes.
export function StopsLoading() {
  return (
    <div className="flex flex-col gap-10">
      <div className="flex flex-col gap-3">
        <SkeletonText className="w-64" />
        <div className="flex flex-wrap gap-2">
          <Skeleton className="h-8 w-32" />
          <Skeleton className="h-8 w-28" />
          <Skeleton className="h-8 w-48" />
        </div>
      </div>
      <SettingsSection {...stopsSection} description={<SkeletonText className="w-32" />}>
        <div className="flex flex-col gap-4">
          {[0, 1].map((i) => (
            <Card key={i}>
              <CardHeader>
                <CardTitle>
                  <SkeletonText className="w-48" />
                </CardTitle>
                <CardDescription>
                  <SkeletonText className="w-72" />
                </CardDescription>
              </CardHeader>
              <CardContent className="gap-4">
                <SkeletonText className="w-64" />
                <div className="flex gap-2">
                  <Skeleton className="h-10 w-24" />
                  <Skeleton className="h-10 w-20" />
                  <Skeleton className="h-10 w-28" />
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      </SettingsSection>
    </div>
  );
}
