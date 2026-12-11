import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Item, ItemContent, ItemMedia } from "@harbinger/ui/components/ui/item";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PickerColumn } from "./picker-column";

// The page while your workspaces are listed, in its own column: its words, two rows in the shape of a workspace's, and
// the way to make another.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col">
      <PickerColumn>
        <div className="flex flex-col gap-2">
          {[0, 1].map((row) => (
            <Item key={row} variant="outline">
              <ItemMedia>
                <Skeleton className="size-8 rounded-lg" />
              </ItemMedia>
              <ItemContent className="min-w-0">
                <SkeletonText className="w-36" />
                <SkeletonText className="w-56" />
              </ItemContent>
            </Item>
          ))}
        </div>
        <div className="flex justify-center">
          <Skeleton className="h-9 w-40" />
        </div>
      </PickerColumn>
    </LoadingRegion>
  );
}
