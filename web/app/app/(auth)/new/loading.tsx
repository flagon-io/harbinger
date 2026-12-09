import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";

import { AuthFrame } from "../_auth/auth-frame";
import { NewWorkspaceFormSkeleton } from "./new-workspace-form";

// The page while who's asking is read, in its own frame and as the likelier page, the first workspace's: its title and
// its longer line (two lines, three on a phone), the form's fields in their words, and who's signed in under it.
// Its lines are fixed widths, as a line of text would be, never wider than a 320-pixel phone.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col">
      <AuthFrame
        width="wide"
        title={<SkeletonText className="mx-auto w-64" />}
        subtitle={
          <>
            <SkeletonText className="mx-auto w-72 sm:w-104" />
            <SkeletonText className="mx-auto w-72 sm:w-104" />
            <SkeletonText className="mx-auto w-72 sm:hidden" />
          </>
        }
        footer={<SkeletonText className="mx-auto w-64 text-sm" />}
      >
        <NewWorkspaceFormSkeleton />
      </AuthFrame>
    </LoadingRegion>
  );
}
