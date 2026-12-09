import { LoadingRegion } from "@harbinger/ui/components/loading";

import { NewWorkspaceColumn } from "./new-workspace-column";
import { NewWorkspaceFormSkeleton } from "./new-workspace-form";

// The page while who's asking is read, in its own column: the heading's lines at their heights, never wider than a
// 320-pixel phone, and the form's fields in their words. The plan isn't drawn: where the install doesn't bill there's
// none, so its skeleton would promise what may never come.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col">
      <NewWorkspaceColumn first={null}>
        <NewWorkspaceFormSkeleton />
      </NewWorkspaceColumn>
    </LoadingRegion>
  );
}
