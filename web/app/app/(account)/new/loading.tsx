import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";

import { AuthFrame } from "@/app/(auth)/_auth/auth-frame";

import { NewWorkspaceFormSkeleton } from "./new-workspace-form";

// The page while who's asking is read, in your account's frame and as the likelier page, the first workspace's: its
// title and its longer line (two lines, three on a phone), and the form's fields in their words. Its lines are fixed
// widths, as a line of text would be, never wider than a 320-pixel phone.
export default function Loading() {
  return (
    <LoadingRegion className="flex flex-1 flex-col">
      <AuthFrame
        inShell
        width="wide"
        title={<SkeletonText className="mx-auto w-64" />}
        subtitle={
          <>
            <SkeletonText className="mx-auto w-72 sm:w-104" />
            <SkeletonText className="mx-auto w-72 sm:w-104" />
            <SkeletonText className="mx-auto w-72 sm:hidden" />
          </>
        }
      >
        <NewWorkspaceFormSkeleton />
      </AuthFrame>
    </LoadingRegion>
  );
}
