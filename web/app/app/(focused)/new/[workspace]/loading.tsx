import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";

import { FocusedCard } from "../../focused-card";

// The step after making a workspace while the workspace and its AI policy are read: the page's question, which doesn't
// wait on either, and its card at the interview's height, whose words (the interview or the form) do.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col">
      <FocusedCard title="What will you use Harbinger for?" description={<SkeletonText className="w-72" />}>
        <div className="h-112" />
      </FocusedCard>
    </LoadingRegion>
  );
}
