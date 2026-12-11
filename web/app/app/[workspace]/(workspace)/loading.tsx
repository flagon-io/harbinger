import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Card, CardContent, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

// The overview while it's asked for, shown at once on a click, inside the sidebar and header, which stay: its page
// header (the welcome and the line under it), the palette's field, and its two cards, so nothing moves when they
// arrive.
export default function Loading() {
  return (
    <LoadingRegion>
      <header className="mb-8 flex flex-col gap-1.5 border-b pb-6">
        <SkeletonText className="w-72 max-w-full text-2xl font-semibold tracking-tight" />
        <SkeletonText className="w-80 max-w-full text-sm" />
      </header>
      <div className="flex flex-col gap-6">
        <Skeleton className="h-10 w-full" />
        <div className="grid gap-6 md:grid-cols-2">
          {["Apps", "Recents"].map((title) => (
            <Card key={title}>
              <CardHeader>
                <CardTitle>{title}</CardTitle>
              </CardHeader>
              <CardContent>
                <SkeletonText className="w-48" />
                <SkeletonText className="w-64" />
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </LoadingRegion>
  );
}
